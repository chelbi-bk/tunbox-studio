//go:build windows

// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package hyperv

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"tunbox/internal/winapp"
)

// InputEvent décrit un événement souris ou clavier envoyé depuis l'écran intégré de TunBox.
type InputEvent struct {
	Type      string  `json:"type"`      // "move", "mousedown", "mouseup", "wheel", "keydown", "keyup", "scancode", "text", "cad"
	NX        float64 `json:"nx"`        // Position X normalisée [0..1]
	NY        float64 `json:"ny"`        // Position Y normalisée [0..1]
	DX        int     `json:"dx"`        // Delta X relatif (repli BIOS/GRUB)
	DY        int     `json:"dy"`        // Delta Y relatif
	Button    int     `json:"button"`    // 0=gauche, 1=milieu, 2=droite
	DeltaY    int     `json:"delta_y"`   // Molette
	VK        int     `json:"vk"`        // Code touche virtuel Windows (VK_*)
	Key       string  `json:"key"`       // Nom touche JS (pour QEMU X11)
	Code      string  `json:"code"`      // Code physique JS
	Scancodes []int   `json:"scancodes"` // Octets PS/2 Set-1 (ex: [0x1E] ou [0xE0, 0x48])
	Text      string  `json:"text"`      // Texte à saisir / coller
}

// InputStatus expose l'état matériel réel du clavier et de la souris sur la VM Hyper-V.
type InputStatus struct {
	Ready         bool   `json:"ready"`
	KeyboardOK    bool   `json:"keyboard_ok"`
	MouseOK       bool   `json:"mouse_ok"`
	AbsoluteMouse bool   `json:"absolute_mouse"`
	LastError     string `json:"last_error"`
}

func encodePS(script string) string {
	full := "$ProgressPreference='SilentlyContinue'\n$WarningPreference='SilentlyContinue'\n$VerbosePreference='SilentlyContinue'\n$InformationPreference='SilentlyContinue'\n" + script
	runes := utf16.Encode([]rune(full))
	raw := make([]byte, len(runes)*2)
	for i, r := range runes {
		raw[i*2] = byte(r)
		raw[i*2+1] = byte(r >> 8)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func rgb565ToRGBA(src []byte, dst *image.RGBA) {
	pix := dst.Pix
	di := 0
	for si := 0; si+1 < len(src) && di+3 < len(pix); si += 2 {
		v := uint16(src[si]) | (uint16(src[si+1]) << 8)
		r5 := byte((v >> 11) & 0x1F)
		g6 := byte((v >> 5) & 0x3F)
		b5 := byte(v & 0x1F)
		pix[di] = (r5 << 3) | (r5 >> 2)
		pix[di+1] = (g6 << 2) | (g6 >> 4)
		pix[di+2] = (b5 << 3) | (b5 >> 2)
		pix[di+3] = 0xFF
		di += 4
	}
}

func fastFrameHash(b []byte) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i+7 < len(b); i += 16 {
		v := binary.LittleEndian.Uint64(b[i : i+8])
		h ^= v
		h *= 1099511628211
	}
	h ^= uint64(len(b))
	return h
}

// sanitizeASCIIForHyperV convertit les accents courants en ASCII sûr pour Msvm_Keyboard.TypeText.
func sanitizeASCIIForHyperV(s string) string {
	repl := strings.NewReplacer(
		"\r\n", "\n", "\r", "\n",
		"é", "e", "è", "e", "ê", "e", "ë", "e",
		"à", "a", "â", "a", "ä", "a",
		"ù", "u", "û", "u", "ü", "u",
		"î", "i", "ï", "i",
		"ô", "o", "ö", "o",
		"ç", "c", "É", "E", "È", "E", "Ê", "E", "À", "A", "Ç", "C",
		"’", "'", "‘", "'", "“", "\"", "”", "\"", "–", "-", "—", "-",
	)
	s = repl.Replace(s)
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		if r == '\n' || r == '\t' || (r >= 0x20 && r <= 0x7E) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// StreamMJPEG diffuse l'écran réel d'une VM Hyper-V dans TunBox avec déduplication de trames et qualité adaptative.
func StreamMJPEG(ctx context.Context, w http.ResponseWriter, ism string, maxWidth int, targetFPS int) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	if maxWidth < 320 || maxWidth > 1920 {
		maxWidth = 1280
	}
	if targetFPS < 2 || targetFPS > 24 {
		targetFPS = 15
	}
	intervalMs := 1000 / targetFPS

	// Pré-chauffer le worker d'entrée clavier/souris dès l'ouverture du flux vidéo
	go func() {
		_, _ = getOrStartInputWorker(ism)
	}()

	script := fmt.Sprintf(`
$vmName = %s
$maxW = %d
$delayMs = %d
$stdout = [System.Console]::OpenStandardOutput()
$magic = [byte[]]@(0x54, 0x42, 0x46, 0x31)
$hdr = New-Object byte[] 24
[Array]::Copy($magic, 0, $hdr, 0, 4)

$vmms = Get-WmiObject -Namespace 'root\virtualization\v2' -Class Msvm_VirtualSystemManagementService
$vmcs = $null
$vssd = $null
$video = $null
$iter = 0

while ($true) {
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  try {
    if ($null -eq $vmcs -or ($iter %% 40 -eq 0)) {
      $vmcs = Get-WmiObject -Namespace 'root\virtualization\v2' -Class Msvm_ComputerSystem -Filter ("ElementName='" + $vmName.Replace("'", "''") + "'")
      if ($null -eq $vmcs -or $vmcs.EnabledState -ne 2) {
        Start-Sleep -Milliseconds 350
        continue
      }
      $vssd = $vmcs.GetRelated('Msvm_VirtualSystemSettingData') | Where-Object { $_.VirtualSystemType -eq 'Microsoft:Hyper-V:System:Realized' } | Select-Object -First 1
      $video = $vmcs.GetRelated('Msvm_VideoHead') | Select-Object -First 1
    }
    $iter++

    $srcW = 1280
    $srcH = 720
    if ($null -ne $video) {
      $rx = [int]$video.CurrentHorizontalResolution
      $ry = [int]$video.CurrentVerticalResolution
      if ($rx -ge 320 -and $ry -ge 200) {
        $srcW = $rx
        $srcH = $ry
      }
    }

    $outW = $srcW
    $outH = $srcH
    if ($outW -gt $maxW) {
      $outW = $maxW
      $outH = [int]([Math]::Round($srcH * ($maxW / [double]$srcW)))
    }
    $outW = $outW - ($outW %% 2)
    $outH = $outH - ($outH %% 2)
    if ($outW -lt 320) { $outW = 320 }
    if ($outH -lt 200) { $outH = 200 }

    $target = $vssd
    if ($null -eq $target) { $target = $vmcs }
    $res = $vmms.GetVirtualSystemThumbnailImage($target, [uint16]$outW, [uint16]$outH)
    $img = $res.ImageData
    if ($null -eq $img -or $img.Length -lt ($outW * $outH * 2)) {
      if ($target -ne $vmcs) {
        $res = $vmms.GetVirtualSystemThumbnailImage($vmcs, [uint16]$outW, [uint16]$outH)
        $img = $res.ImageData
      }
    }

    if ($null -ne $img -and $img.Length -ge ($outW * $outH * 2)) {
      $len = $outW * $outH * 2
      [Array]::Copy([BitConverter]::GetBytes([uint32]$outW), 0, $hdr, 4, 4)
      [Array]::Copy([BitConverter]::GetBytes([uint32]$outH), 0, $hdr, 8, 4)
      [Array]::Copy([BitConverter]::GetBytes([uint32]$srcW), 0, $hdr, 12, 4)
      [Array]::Copy([BitConverter]::GetBytes([uint32]$srcH), 0, $hdr, 16, 4)
      [Array]::Copy([BitConverter]::GetBytes([uint32]$len),  0, $hdr, 20, 4)
      $stdout.Write($hdr, 0, 24)
      $stdout.Write($img, 0, $len)
      $stdout.Flush()
    }
  } catch {
    $vmcs = $null
    Start-Sleep -Milliseconds 300
  }

  $elapsed = $sw.ElapsedMilliseconds
  if ($elapsed -lt $delayMs) {
    Start-Sleep -Milliseconds ($delayMs - $elapsed)
  }
}
`, psQuote(ism), maxWidth, intervalMs)

	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-InputFormat", "None", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePS(script))
	winapp.HideCommandWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=tunboxframe")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	flusher, _ := w.(http.Flusher)

	br := bufio.NewReaderSize(stdout, 512*1024)
	var (
		rgba       *image.RGBA
		rawBuf     []byte
		jpegBuf    bytes.Buffer
		lastHash   uint64
		staticCnt  int
		lastSentAt time.Time
	)

	magic := []byte{'T', 'B', 'F', '1'}
	for {
		if ctx.Err() != nil {
			return nil
		}
		matched := 0
		for matched < 4 {
			b, rerr := br.ReadByte()
			if rerr != nil {
				return nil
			}
			if b == magic[matched] {
				matched++
			} else if b == magic[0] {
				matched = 1
			} else {
				matched = 0
			}
		}

		var meta [20]byte
		if _, err := io.ReadFull(br, meta[:]); err != nil {
			return nil
		}
		fw := int(binary.LittleEndian.Uint32(meta[0:4]))
		fh := int(binary.LittleEndian.Uint32(meta[4:8]))
		dataLen := int(binary.LittleEndian.Uint32(meta[16:20]))

		if fw < 64 || fw > 4096 || fh < 64 || fh > 4096 || dataLen != fw*fh*2 {
			continue
		}
		if cap(rawBuf) < dataLen {
			rawBuf = make([]byte, dataLen)
		}
		rawBuf = rawBuf[:dataLen]
		if _, err := io.ReadFull(br, rawBuf); err != nil {
			return nil
		}

		h := fastFrameHash(rawBuf)
		quality := 76
		if h == lastHash && !lastSentAt.IsZero() {
			staticCnt++
			if staticCnt == 2 {
				quality = 90
			} else if time.Since(lastSentAt) < 1500*time.Millisecond {
				continue
			} else {
				quality = 88
			}
		} else {
			lastHash = h
			staticCnt = 0
		}

		if rgba == nil || rgba.Rect.Dx() != fw || rgba.Rect.Dy() != fh {
			rgba = image.NewRGBA(image.Rect(0, 0, fw, fh))
		}
		rgb565ToRGBA(rawBuf, rgba)

		jpegBuf.Reset()
		if err := jpeg.Encode(&jpegBuf, rgba, &jpeg.Options{Quality: quality}); err != nil {
			continue
		}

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
		lastSentAt = time.Now()
	}
}

// --- Worker persistant Clavier (Scancodes PS/2 Set-1) & Souris (HID Absolu + Relatif) ---

type inputWorker struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	dead     bool
	lastUsed time.Time
	status   InputStatus
}

var (
	workersMu sync.Mutex
	workers   = map[string]*inputWorker{}
)

// GetInputStatus retourne l'état matériel en direct du clavier et de la souris Hyper-V.
func GetInputStatus(ism string) InputStatus {
	key := strings.ToLower(ism)
	workersMu.Lock()
	w := workers[key]
	workersMu.Unlock()
	if w == nil {
		return InputStatus{}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.status
}

func getOrStartInputWorker(ism string) (*inputWorker, error) {
	key := strings.ToLower(ism)
	workersMu.Lock()
	if w, ok := workers[key]; ok {
		w.mu.Lock()
		alive := !w.dead
		if alive {
			w.lastUsed = time.Now()
		}
		w.mu.Unlock()
		if alive {
			workersMu.Unlock()
			return w, nil
		}
		delete(workers, key)
	}
	workersMu.Unlock()

	// Correctif critique PowerShell 5.1 :
	// -InputFormat None + [System.Console]::OpenStandardInput() garantit la lecture stdin sans EOF silencieux.
	script := fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$vmName = %s
$vmcs = $null
$kbd = $null
$mouse = $null
$isAbs = $true
$n = 0

function Write-Status([string]$msg) {
  [System.Console]::Out.WriteLine($msg)
  [System.Console]::Out.Flush()
}

function Ensure-Devices {
  try {
    $safeName = $vmName.Replace("'", "''")
    $script:vmcs = Get-WmiObject -Namespace 'root\virtualization\v2' -Class Msvm_ComputerSystem -Filter "ElementName='$safeName'" | Select-Object -First 1
    if ($null -ne $script:vmcs -and $script:vmcs.EnabledState -eq 2) {
      $guid = $script:vmcs.Name
      $script:kbd = Get-WmiObject -Namespace 'root\virtualization\v2' -Class Msvm_Keyboard -Filter "SystemName='$guid'" | Select-Object -First 1
      if ($null -eq $script:kbd) {
        $script:kbd = $script:vmcs.GetRelated('Msvm_Keyboard') | Select-Object -First 1
      }
      $script:mouse = Get-WmiObject -Namespace 'root\virtualization\v2' -Class Msvm_SyntheticMouse -Filter "SystemName='$guid'" | Select-Object -First 1
      if ($null -eq $script:mouse) {
        $script:mouse = $script:vmcs.GetRelated('Msvm_SyntheticMouse') | Select-Object -First 1
      }
      if ($null -ne $script:mouse) {
        $script:isAbs = $true
      }
      $kFlag = if ($null -ne $script:kbd) { 1 } else { 0 }
      $mFlag = if ($null -ne $script:mouse) { 1 } else { 0 }
      $aFlag = if ($script:isAbs) { 1 } else { 0 }
      Write-Status ("READY kbd=$kFlag mouse=$mFlag abs=$aFlag")
    } else {
      Write-Status "ERR VM non demarree"
    }
  } catch {
    Write-Status ("ERR Ensure: " + $_.Exception.Message)
  }
}

Ensure-Devices

$inStream = [System.Console]::OpenStandardInput()
$reader = New-Object System.IO.StreamReader($inStream, [System.Text.Encoding]::UTF8)

while ($true) {
  $line = $reader.ReadLine()
  if ($null -eq $line) { break }
  $line = $line.Trim()
  if ($line -eq '') { continue }
  if ($line -eq 'QUIT') { break }
  try {
    if ($null -eq $kbd -or $null -eq $mouse -or ($n %% 200 -eq 0)) {
      Ensure-Devices
    }
    $n++
    $parts = $line -split ' ', 5
    $op = $parts[0]
    switch ($op) {
      'M' {
        if ($null -ne $mouse -and $parts.Length -ge 3) {
          $nx = [double]::Parse($parts[1], [System.Globalization.CultureInfo]::InvariantCulture)
          $ny = [double]::Parse($parts[2], [System.Globalization.CultureInfo]::InvariantCulture)
          $px = [int]([Math]::Max(1, [Math]::Min(32767, [Math]::Round($nx * 32766.0) + 1)))
          $py = [int]([Math]::Max(1, [Math]::Min(32767, [Math]::Round($ny * 32766.0) + 1)))
          $null = Invoke-WmiMethod -InputObject $mouse -Name SetAbsolutePosition -ArgumentList @([int]$px, [int]$py)
        }
      }
      'C' {
        if ($null -ne $mouse -and $parts.Length -ge 4) {
          $nx = [double]::Parse($parts[1], [System.Globalization.CultureInfo]::InvariantCulture)
          $ny = [double]::Parse($parts[2], [System.Globalization.CultureInfo]::InvariantCulture)
          $btn = [uint32]$parts[3]
          $px = [int]([Math]::Max(1, [Math]::Min(32767, [Math]::Round($nx * 32766.0) + 1)))
          $py = [int]([Math]::Max(1, [Math]::Min(32767, [Math]::Round($ny * 32766.0) + 1)))
          $null = Invoke-WmiMethod -InputObject $mouse -Name SetAbsolutePosition -ArgumentList @([int]$px, [int]$py)
          Start-Sleep -Milliseconds 12
          $null = Invoke-WmiMethod -InputObject $mouse -Name SetButtonState -ArgumentList @([uint32]$btn, [bool]$true)
          Start-Sleep -Milliseconds 18
          $null = Invoke-WmiMethod -InputObject $mouse -Name SetButtonState -ArgumentList @([uint32]$btn, [bool]$false)
        }
      }
      'B' {
        if ($null -ne $mouse -and $parts.Length -ge 3) {
          $btn = [uint32]$parts[1]
          $down = ($parts[2] -eq '1')
          $null = Invoke-WmiMethod -InputObject $mouse -Name SetButtonState -ArgumentList @([uint32]$btn, [bool]$down)
        }
      }
      'W' {
        if ($null -ne $mouse -and $parts.Length -ge 2) {
          $delta = [int]$parts[1]
          $null = Invoke-WmiMethod -InputObject $mouse -Name SetScrollPosition -ArgumentList @([int]$delta)
        }
      }
      'SC' {
        if ($null -ne $kbd -and $parts.Length -ge 2) {
          $hexItems = $parts[1] -split ','
          [byte[]]$bytes = @()
          foreach ($h in $hexItems) {
            if ($h -ne '') { $bytes += [byte]([Convert]::ToInt32($h, 16)) }
          }
          if ($bytes.Length -gt 0) {
            $null = Invoke-WmiMethod -InputObject $kbd -Name TypeScancodes -ArgumentList (,[byte[]]$bytes)
          }
        }
      }
      'KD' {
        if ($null -ne $kbd -and $parts.Length -ge 2) {
          $null = $kbd.PressKey([uint32]$parts[1])
        }
      }
      'KU' {
        if ($null -ne $kbd -and $parts.Length -ge 2) {
          $null = $kbd.ReleaseKey([uint32]$parts[1])
        }
      }
      'CAD' {
        if ($null -ne $kbd) {
          $null = $kbd.TypeCtrlAltDel()
        }
      }
      'TXT' {
        if ($null -ne $kbd -and $parts.Length -ge 2) {
          $rawBytes = [Convert]::FromBase64String($parts[1])
          $txt = [System.Text.Encoding]::UTF8.GetString($rawBytes)
          for ($off = 0; $off -lt $txt.Length; $off += 96) {
            $take = [Math]::Min(96, $txt.Length - $off)
            $null = Invoke-WmiMethod -InputObject $kbd -Name TypeText -ArgumentList @([string]$txt.Substring($off, $take))
          }
        }
      }
      'TXTE' {
        if ($null -ne $kbd) {
          if ($parts.Length -ge 2 -and $parts[1] -ne '') {
            $rawBytes = [Convert]::FromBase64String($parts[1])
            $txt = [System.Text.Encoding]::UTF8.GetString($rawBytes)
            for ($off = 0; $off -lt $txt.Length; $off += 96) {
              $take = [Math]::Min(96, $txt.Length - $off)
              $null = Invoke-WmiMethod -InputObject $kbd -Name TypeText -ArgumentList @([string]$txt.Substring($off, $take))
            }
            Start-Sleep -Milliseconds 15
          }
          [byte[]]$enterSc = @(0x1C, 0x9C)
          $null = Invoke-WmiMethod -InputObject $kbd -Name TypeScancodes -ArgumentList (,[byte[]]$enterSc)
        }
      }
    }
  } catch {
    Write-Status ("ERR " + $op + ": " + $_.Exception.Message)
    $kbd = $null
    $mouse = $null
  }
}
`, psQuote(ism))

	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-InputFormat", "None", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encodePS(script))
	winapp.HideCommandWindow(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	w := &inputWorker{
		cmd:      cmd,
		stdin:    stdin,
		lastUsed: time.Now(),
	}

	workersMu.Lock()
	workers[key] = w
	workersMu.Unlock()

	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "READY ") {
				w.mu.Lock()
				firstReady := !w.status.Ready
				w.status.Ready = true
				w.status.KeyboardOK = strings.Contains(line, "kbd=1")
				w.status.MouseOK = strings.Contains(line, "mouse=1")
				w.status.AbsoluteMouse = strings.Contains(line, "abs=1")
				w.status.LastError = ""
				w.mu.Unlock()
				if firstReady {
					appendLog(ism, "[Input] "+line)
				}
			} else if strings.HasPrefix(line, "ERR ") {
				msg := strings.TrimPrefix(line, "ERR ")
				w.mu.Lock()
				w.status.LastError = msg
				w.mu.Unlock()
				appendLog(ism, "[Input] "+msg)
			}
		}
	}()

	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			txt := strings.TrimSpace(sc.Text())
			if txt != "" {
				w.mu.Lock()
				w.status.LastError = txt
				w.mu.Unlock()
				appendLog(ism, "[Input-Stderr] "+txt)
			}
		}
	}()

	go func() {
		_ = cmd.Wait()
		w.mu.Lock()
		w.dead = true
		w.status.Ready = false
		w.mu.Unlock()
		workersMu.Lock()
		if workers[key] == w {
			delete(workers, key)
		}
		workersMu.Unlock()
	}()

	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			w.mu.Lock()
			dead := w.dead
			idle := time.Since(w.lastUsed) > 180*time.Second
			w.mu.Unlock()
			if dead {
				return
			}
			if idle {
				CloseInputWorker(ism)
				return
			}
		}
	}()

	return w, nil
}

// CloseInputWorker ferme proprement le worker d'entrée clavier/souris d'une VM.
func CloseInputWorker(ism string) {
	key := strings.ToLower(ism)
	workersMu.Lock()
	w, ok := workers[key]
	if ok {
		delete(workers, key)
	}
	workersMu.Unlock()
	if !ok || w == nil {
		return
	}
	w.mu.Lock()
	w.dead = true
	if w.stdin != nil {
		_, _ = io.WriteString(w.stdin, "QUIT\n")
		_ = w.stdin.Close()
	}
	proc := w.cmd.Process
	w.mu.Unlock()
	if proc != nil {
		_ = proc.Kill()
	}
}

// SendInput transmet un événement souris ou clavier (Scancodes PS/2 + HID absolu/relatif) à la VM Hyper-V.
func SendInput(ism string, ev InputEvent) error {
	w, err := getOrStartInputWorker(ism)
	if err != nil {
		return err
	}

	var line string
	switch ev.Type {
	case "move":
		line = fmt.Sprintf("M %.5f %.5f %d %d\n", ev.NX, ev.NY, ev.DX, ev.DY)
	case "click":
		btnIdx := 1
		if ev.Button == 2 {
			btnIdx = 2
		} else if ev.Button == 1 {
			btnIdx = 3
		}
		line = fmt.Sprintf("C %.5f %.5f %d\n", ev.NX, ev.NY, btnIdx)
	case "mousedown", "mouseup":
		btnIdx := 1
		if ev.Button == 2 {
			btnIdx = 2
		} else if ev.Button == 1 {
			btnIdx = 3
		}
		down := 0
		if ev.Type == "mousedown" {
			down = 1
		}
		line = fmt.Sprintf("M %.5f %.5f %d %d\nB %d %d\n", ev.NX, ev.NY, ev.DX, ev.DY, btnIdx, down)
	case "wheel":
		delta := -1
		if ev.DeltaY < 0 {
			delta = 1
		}
		line = fmt.Sprintf("W %d\n", delta)
	case "scancode":
		if len(ev.Scancodes) == 0 {
			return nil
		}
		hexes := make([]string, 0, len(ev.Scancodes))
		for _, sc := range ev.Scancodes {
			if sc >= 0 && sc <= 255 {
				hexes = append(hexes, fmt.Sprintf("%02X", sc))
			}
		}
		if len(hexes) == 0 {
			return nil
		}
		line = "SC " + strings.Join(hexes, ",") + "\n"
	case "keydown":
		if ev.VK <= 0 {
			return nil
		}
		line = fmt.Sprintf("KD %d\n", ev.VK)
	case "keyup":
		if ev.VK <= 0 {
			return nil
		}
		line = fmt.Sprintf("KU %d\n", ev.VK)
	case "cad":
		line = "CAD\n"
	case "text":
		safeTxt := sanitizeASCIIForHyperV(ev.Text)
		if safeTxt == "" {
			return nil
		}
		b64 := base64.StdEncoding.EncodeToString([]byte(safeTxt))
		line = fmt.Sprintf("TXT %s\n", b64)
	case "text_enter":
		safeTxt := sanitizeASCIIForHyperV(ev.Text)
		b64 := base64.StdEncoding.EncodeToString([]byte(safeTxt))
		line = fmt.Sprintf("TXTE %s\n", b64)
	default:
		return nil
	}

	w.mu.Lock()
	if w.dead {
		w.mu.Unlock()
		return fmt.Errorf("worker input redémarré")
	}
	w.lastUsed = time.Now()
	_, werr := io.WriteString(w.stdin, line)
	w.mu.Unlock()
	if werr != nil {
		CloseInputWorker(ism)
		return werr
	}
	return nil
}

// StopAllWorkers ferme proprement tous les workers PowerShell d'entrée Hyper-V à la fermeture de TunBox.
func StopAllWorkers() {
	workersMu.Lock()
	list := make([]*inputWorker, 0, len(workers))
	for k, w := range workers {
		list = append(list, w)
		delete(workers, k)
	}
	workersMu.Unlock()
	for _, w := range list {
		w.mu.Lock()
		w.dead = true
		if w.stdin != nil {
			_ = w.stdin.Close()
		}
		if w.cmd != nil && w.cmd.Process != nil {
			_ = w.cmd.Process.Kill()
		}
		w.mu.Unlock()
	}
}
