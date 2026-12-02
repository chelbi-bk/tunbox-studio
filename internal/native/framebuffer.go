// Copyright (C) 2026 chelbi-bk (TunBox Studio 5.0 Kerkennah)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial

package native

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	FramebufferGPA    = 0xE0000000
	FramebufferWidth  = 800
	FramebufferHeight = 600
	FramebufferBPP    = 32
	FramebufferPitch  = FramebufferWidth * 4
	FramebufferSize   = FramebufferPitch * FramebufferHeight // 1,920,000 bytes (aligned to 2MB)
	FramebufferAlloc  = 2 * 1024 * 1024
)

// FramebufferDevice encapsule la mémoire vidéo linéaire partagée entre le vCPU WHPX et l'interface TunBox.
type FramebufferDevice struct {
	mu     sync.RWMutex
	mem    []byte
	width  int
	height int
}

func NewFramebufferDevice(mem []byte) *FramebufferDevice {
	fb := &FramebufferDevice{
		mem:    mem,
		width:  FramebufferWidth,
		height: FramebufferHeight,
	}
	fb.DrawBootBanner()
	return fb
}

// DrawBootBanner dessine un fond dégradé Kerkennah 5.0 initial dans la VRAM avant que le noyau n'écrive dessus.
func (f *FramebufferDevice) DrawBootBanner() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.mem) < FramebufferSize {
		return
	}
	for y := 0; y < f.height; y++ {
		for x := 0; x < f.width; x++ {
			off := (y*f.width + x) * 4
			// BGRA : dégradé bleu abyssal -> turquoise Kerkennah
			f.mem[off+0] = byte(28 + (y*45)/f.height)  // B
			f.mem[off+1] = byte(12 + (x*55)/f.width)   // G
			f.mem[off+2] = byte(6 + (y*12)/f.height)   // R
			f.mem[off+3] = 0xFF                        // A
		}
	}
}

// EncodeJPEG capture instantanément le Framebuffer linéaire en image JPEG (0% PowerShell).
func (f *FramebufferDevice) EncodeJPEG(quality int) ([]byte, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if len(f.mem) < FramebufferSize {
		return nil, fmt.Errorf("framebuffer non initialisé")
	}
	rgba := image.NewRGBA(image.Rect(0, 0, f.width, f.height))
	pix := rgba.Pix
	for i := 0; i < FramebufferSize; i += 4 {
		// BGRA -> RGBA
		pix[i+0] = f.mem[i+2]
		pix[i+1] = f.mem[i+1]
		pix[i+2] = f.mem[i+0]
		pix[i+3] = 0xFF
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, rgba, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// StreamNativeFramebuffer diffuse le Framebuffer matériel WHPX en MJPEG vers l'UI TunBox 5.0.
func StreamNativeFramebuffer(ctx context.Context, w http.ResponseWriter, fps int) error {
	if fps < 2 || fps > 30 {
		fps = 12
	}
	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=kerkennahfb")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	flusher, _ := w.(http.Flusher)

	ticker := time.NewTicker(time.Second / time.Duration(fps))
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			fb := getActiveFramebuffer()
			if fb == nil {
				continue
			}
			jpg, err := fb.EncodeJPEG(80)
			if err != nil {
				continue
			}
			hdr := fmt.Sprintf("--kerkennahfb\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(jpg))
			if _, err := io.WriteString(w, hdr); err != nil {
				return nil
			}
			if _, err := w.Write(jpg); err != nil {
				return nil
			}
			if _, err := io.WriteString(w, "\r\n"); err != nil {
				return nil
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
	}
}
