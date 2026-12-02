// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package vm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type vncSession struct {
	mu          sync.Mutex
	conn        net.Conn
	width       int
	height      int
	buttonMask  byte
	lastX       uint16
	lastY       uint16
}

var (
	vncMu       sync.Mutex
	vncSessions = map[string]*vncSession{}
)

func dialVNC(port int) (net.Conn, *bufio.Reader, int, int, error) {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 3*time.Second)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	br := bufio.NewReaderSize(conn, 256*1024)

	// 1. Handshake RFB Version (12 bytes)
	var ver [12]byte
	if _, err := io.ReadFull(br, ver[:]); err != nil {
		conn.Close()
		return nil, nil, 0, 0, err
	}
	if _, err := conn.Write([]byte("RFB 003.008\n")); err != nil {
		conn.Close()
		return nil, nil, 0, 0, err
	}

	// 2. Security Types
	numSec, err := br.ReadByte()
	if err != nil || numSec == 0 {
		conn.Close()
		return nil, nil, 0, 0, fmt.Errorf("VNC security handshake failed")
	}
	secTypes := make([]byte, numSec)
	if _, err := io.ReadFull(br, secTypes); err != nil {
		conn.Close()
		return nil, nil, 0, 0, err
	}
	if _, err := conn.Write([]byte{1}); err != nil { // SecurityType = None (1)
		conn.Close()
		return nil, nil, 0, 0, err
	}
	var secResult uint32
	if err := binary.Read(br, binary.BigEndian, &secResult); err != nil || secResult != 0 {
		conn.Close()
		return nil, nil, 0, 0, fmt.Errorf("VNC auth rejected (%d)", secResult)
	}

	// 3. ClientInit (shared = 1)
	if _, err := conn.Write([]byte{1}); err != nil {
		conn.Close()
		return nil, nil, 0, 0, err
	}

	// 4. ServerInit (24 bytes + name)
	var initHdr [24]byte
	if _, err := io.ReadFull(br, initHdr[:]); err != nil {
		conn.Close()
		return nil, nil, 0, 0, err
	}
	w := int(binary.BigEndian.Uint16(initHdr[0:2]))
	h := int(binary.BigEndian.Uint16(initHdr[2:4]))
	nameLen := int(binary.BigEndian.Uint32(initHdr[20:24]))
	if nameLen > 0 && nameLen < 4096 {
		_, _ = io.CopyN(io.Discard, br, int64(nameLen))
	}

	// 5. SetPixelFormat: 32bpp, depth 24, little-endian, true-color, R=shift 0, G=shift 8, B=shift 16 (exact RGBA byte order!)
	var pf [20]byte
	pf[0] = 0 // SetPixelFormat
	pf[4] = 32 // bits-per-pixel
	pf[5] = 24 // depth
	pf[6] = 0  // big-endian = false
	pf[7] = 1  // true-color = true
	binary.BigEndian.PutUint16(pf[8:10], 255)  // red-max
	binary.BigEndian.PutUint16(pf[10:12], 255) // green-max
	binary.BigEndian.PutUint16(pf[12:14], 255) // blue-max
	pf[14] = 0  // red-shift
	pf[15] = 8  // green-shift
	pf[16] = 16 // blue-shift
	if _, err := conn.Write(pf[:]); err != nil {
		conn.Close()
		return nil, nil, 0, 0, err
	}

	// 6. SetEncodings: Raw (0), CopyRect (1), DesktopSize (-223)
	var enc [16]byte
	enc[0] = 2 // SetEncodings
	binary.BigEndian.PutUint16(enc[2:4], 3)
	binary.BigEndian.PutUint32(enc[4:8], 0)
	binary.BigEndian.PutUint32(enc[8:12], 1)
	desks := int32(-223)
	binary.BigEndian.PutUint32(enc[12:16], uint32(desks))
	if _, err := conn.Write(enc[:]); err != nil {
		conn.Close()
		return nil, nil, 0, 0, err
	}

	return conn, br, w, h, nil
}

func sendFBUpdateReq(conn net.Conn, inc byte, w, h int) error {
	var req [10]byte
	req[0] = 3 // FramebufferUpdateRequest
	req[1] = inc
	binary.BigEndian.PutUint16(req[6:8], uint16(w))
	binary.BigEndian.PutUint16(req[8:10], uint16(h))
	_, err := conn.Write(req[:])
	return err
}

// StreamQEMUMJPEG diffuse l'écran VNC d'une VM QEMU directement dans TunBox (MJPEG).
func StreamQEMUMJPEG(ctx context.Context, w http.ResponseWriter, ism string, targetFPS int) error {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return err
	}
	if cfg.PortVNC < 5900 {
		return fmt.Errorf("port VNC non configuré pour '%s'", ism)
	}
	if targetFPS < 2 || targetFPS > 25 {
		targetFPS = 15
	}
	minFrameGap := time.Second / time.Duration(targetFPS)

	var (
		conn net.Conn
		br   *bufio.Reader
		fw   int
		fh   int
	)
	for attempt := 0; attempt < 20; attempt++ {
		if ctx.Err() != nil {
			return nil
		}
		conn, br, fw, fh, err = dialVNC(cfg.PortVNC)
		if err == nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if err != nil {
		return fmt.Errorf("écran intégré QEMU indisponible sur 127.0.0.1:%d (vérifie que la VM est en mode Écran Intégré et démarrée)", cfg.PortVNC)
	}
	defer conn.Close()

	key := strings.ToLower(ism)
	sess := &vncSession{conn: conn, width: fw, height: fh}
	vncMu.Lock()
	vncSessions[key] = sess
	vncMu.Unlock()
	defer func() {
		vncMu.Lock()
		if vncSessions[key] == sess {
			delete(vncSessions, key)
		}
		vncMu.Unlock()
	}()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=tunboxframe")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	flusher, _ := w.(http.Flusher)

	rgba := image.NewRGBA(image.Rect(0, 0, fw, fh))
	var jpegBuf bytes.Buffer
	var rowBuf []byte

	sess.mu.Lock()
	err = sendFBUpdateReq(conn, 0, fw, fh)
	sess.mu.Unlock()
	if err != nil {
		return nil
	}

	lastSent := time.Time{}

	for {
		if ctx.Err() != nil {
			return nil
		}
		msgType, rerr := br.ReadByte()
		if rerr != nil {
			return nil
		}

		switch msgType {
		case 0: // FramebufferUpdate
			_, _ = br.ReadByte() // padding
			var numRects uint16
			if err := binary.Read(br, binary.BigEndian, &numRects); err != nil {
				return nil
			}
			for r := 0; r < int(numRects); r++ {
				var rhdr [12]byte
				if _, err := io.ReadFull(br, rhdr[:]); err != nil {
					return nil
				}
				rx := int(binary.BigEndian.Uint16(rhdr[0:2]))
				ry := int(binary.BigEndian.Uint16(rhdr[2:4]))
				rw := int(binary.BigEndian.Uint16(rhdr[4:6]))
				rh := int(binary.BigEndian.Uint16(rhdr[6:8]))
				enc := int32(binary.BigEndian.Uint32(rhdr[8:12]))

				switch enc {
				case -223: // DesktopSize pseudo-encoding
					if rw > 0 && rh > 0 && rw <= 4096 && rh <= 4096 {
						fw, fh = rw, rh
						rgba = image.NewRGBA(image.Rect(0, 0, fw, fh))
						sess.mu.Lock()
						sess.width, sess.height = fw, fh
						sess.mu.Unlock()
					}
				case 0: // Raw
					rowBytes := rw * 4
					if cap(rowBuf) < rowBytes {
						rowBuf = make([]byte, rowBytes)
					}
					rowBuf = rowBuf[:rowBytes]
					for y := 0; y < rh; y++ {
						if _, err := io.ReadFull(br, rowBuf); err != nil {
							return nil
						}
						dy := ry + y
						if dy >= 0 && dy < fh && rx >= 0 && rx+rw <= fw {
							off := dy*rgba.Stride + rx*4
							copy(rgba.Pix[off:off+rowBytes], rowBuf)
							// Forcer alpha = 255
							for a := 3; a < rowBytes; a += 4 {
								rgba.Pix[off+a] = 0xFF
							}
						}
					}
				case 1: // CopyRect
					var srcPos [4]byte
					if _, err := io.ReadFull(br, srcPos[:]); err != nil {
						return nil
					}
					sx := int(binary.BigEndian.Uint16(srcPos[0:2]))
					sy := int(binary.BigEndian.Uint16(srcPos[2:4]))
					tmp := make([]byte, rw*rh*4)
					for y := 0; y < rh; y++ {
						if sy+y >= 0 && sy+y < fh && sx >= 0 && sx+rw <= fw {
							srcOff := (sy+y)*rgba.Stride + sx*4
							copy(tmp[y*rw*4:(y+1)*rw*4], rgba.Pix[srcOff:srcOff+rw*4])
						}
					}
					for y := 0; y < rh; y++ {
						if ry+y >= 0 && ry+y < fh && rx >= 0 && rx+rw <= fw {
							dstOff := (ry+y)*rgba.Stride + rx*4
							copy(rgba.Pix[dstOff:dstOff+rw*4], tmp[y*rw*4:(y+1)*rw*4])
						}
					}
				default:
					return nil
				}
			}

			if time.Since(lastSent) >= minFrameGap {
				jpegBuf.Reset()
				if err := jpeg.Encode(&jpegBuf, rgba, &jpeg.Options{Quality: 80}); err == nil {
					hdr := fmt.Sprintf("--tunboxframe\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", jpegBuf.Len())
					if _, err := io.WriteString(w, hdr); err != nil {
						return nil
					}
					if _, err := w.Write(jpegBuf.Bytes()); err != nil {
						return nil
					}
					if _, err := io.WriteString(w, "\r\n"); err != nil {
						return nil
					}
					if flusher != nil {
						flusher.Flush()
					}
					lastSent = time.Now()
				}
			}

			sess.mu.Lock()
			err = sendFBUpdateReq(conn, 1, fw, fh)
			sess.mu.Unlock()
			if err != nil {
				return nil
			}

		case 1: // SetColourMapEntries
			var hdr [5]byte
			if _, err := io.ReadFull(br, hdr[:]); err != nil {
				return nil
			}
			n := int(binary.BigEndian.Uint16(hdr[3:5]))
			_, _ = io.CopyN(io.Discard, br, int64(n*6))

		case 2: // Bell
			// ignore

		case 3: // ServerCutText
			var hdr [7]byte
			if _, err := io.ReadFull(br, hdr[:]); err != nil {
				return nil
			}
			n := int(binary.BigEndian.Uint32(hdr[3:7]))
			_, _ = io.CopyN(io.Discard, br, int64(n))
		}
	}
}

func jsKeyToX11Keysym(key, code string) uint32 {
	switch key {
	case "Backspace":
		return 0xFF08
	case "Tab":
		return 0xFF09
	case "Enter":
		return 0xFF0D
	case "Escape":
		return 0xFF1B
	case "Insert":
		return 0xFF63
	case "Delete":
		return 0xFFFF
	case "Home":
		return 0xFF50
	case "End":
		return 0xFF57
	case "PageUp":
		return 0xFF55
	case "PageDown":
		return 0xFF56
	case "ArrowLeft":
		return 0xFF51
	case "ArrowUp":
		return 0xFF52
	case "ArrowRight":
		return 0xFF53
	case "ArrowDown":
		return 0xFF54
	case "Shift":
		if code == "ShiftRight" {
			return 0xFFE2
		}
		return 0xFFE1
	case "Control":
		if code == "ControlRight" {
			return 0xFFE4
		}
		return 0xFFE3
	case "Alt":
		return 0xFFE9
	case "AltGraph":
		return 0xFE03
	case "Meta":
		return 0xFFEB
	case "F1":
		return 0xFFBE
	case "F2":
		return 0xFFBF
	case "F3":
		return 0xFFC0
	case "F4":
		return 0xFFC1
	case "F5":
		return 0xFFC2
	case "F6":
		return 0xFFC3
	case "F7":
		return 0xFFC4
	case "F8":
		return 0xFFC5
	case "F9":
		return 0xFFC6
	case "F10":
		return 0xFFC7
	case "F11":
		return 0xFFC8
	case "F12":
		return 0xFFC9
	}
	runes := []rune(key)
	if len(runes) == 1 && runes[0] >= 0x20 && runes[0] <= 0xFF {
		return uint32(runes[0])
	}
	return 0
}

func sendVNCKey(conn net.Conn, down byte, keysym uint32) error {
	var msg [8]byte
	msg[0] = 4 // KeyEvent
	msg[1] = down
	binary.BigEndian.PutUint32(msg[4:8], keysym)
	_, err := conn.Write(msg[:])
	return err
}

func sendVNCPointer(conn net.Conn, mask byte, x, y uint16) error {
	var msg [6]byte
	msg[0] = 5 // PointerEvent
	msg[1] = mask
	binary.BigEndian.PutUint16(msg[2:4], x)
	binary.BigEndian.PutUint16(msg[4:6], y)
	_, err := conn.Write(msg[:])
	return err
}

// SendQEMUInput transmet souris & clavier à la session VNC active d'une VM QEMU.
func SendQEMUInput(ism, evType string, nx, ny float64, button, deltaY int, key, code, text string) error {
	vncMu.Lock()
	sess, ok := vncSessions[strings.ToLower(ism)]
	vncMu.Unlock()
	if !ok || sess == nil {
		return nil
	}

	sess.mu.Lock()
	defer sess.mu.Unlock()

	clampPos := func() (uint16, uint16) {
		px := int(nx * float64(sess.width))
		py := int(ny * float64(sess.height))
		if px < 0 {
			px = 0
		}
		if py < 0 {
			py = 0
		}
		if px >= sess.width && sess.width > 0 {
			px = sess.width - 1
		}
		if py >= sess.height && sess.height > 0 {
			py = sess.height - 1
		}
		sess.lastX = uint16(px)
		sess.lastY = uint16(py)
		return sess.lastX, sess.lastY
	}

	switch evType {
	case "move":
		x, y := clampPos()
		return sendVNCPointer(sess.conn, sess.buttonMask, x, y)
	case "mousedown", "mouseup":
		x, y := clampPos()
		var bit byte = 1 // left
		if button == 1 {
			bit = 2 // middle
		} else if button == 2 {
			bit = 4 // right
		}
		if evType == "mousedown" {
			sess.buttonMask |= bit
		} else {
			sess.buttonMask &^= bit
		}
		return sendVNCPointer(sess.conn, sess.buttonMask, x, y)
	case "wheel":
		var bit byte = 16 // scroll down
		if deltaY < 0 {
			bit = 8 // scroll up
		}
		_ = sendVNCPointer(sess.conn, sess.buttonMask|bit, sess.lastX, sess.lastY)
		return sendVNCPointer(sess.conn, sess.buttonMask, sess.lastX, sess.lastY)
	case "keydown", "keyup":
		ks := jsKeyToX11Keysym(key, code)
		if ks == 0 {
			return nil
		}
		var down byte
		if evType == "keydown" {
			down = 1
		}
		return sendVNCKey(sess.conn, down, ks)
	case "cad":
		_ = sendVNCKey(sess.conn, 1, 0xFFE3)
		_ = sendVNCKey(sess.conn, 1, 0xFFE9)
		_ = sendVNCKey(sess.conn, 1, 0xFFFF)
		_ = sendVNCKey(sess.conn, 0, 0xFFFF)
		_ = sendVNCKey(sess.conn, 0, 0xFFE9)
		return sendVNCKey(sess.conn, 0, 0xFFE3)
	case "text":
		for _, r := range text {
			if r == '\n' {
				_ = sendVNCKey(sess.conn, 1, 0xFF0D)
				_ = sendVNCKey(sess.conn, 0, 0xFF0D)
			} else if r >= 0x20 && r <= 0xFF {
				_ = sendVNCKey(sess.conn, 1, uint32(r))
				_ = sendVNCKey(sess.conn, 0, uint32(r))
			}
		}
		return nil
	}
	return nil
}
