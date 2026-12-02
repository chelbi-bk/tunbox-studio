// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package native

import (
	"sync"
	"time"
)

// CMOSRTC provides the conventional 0x70/0x71 CMOS register interface.
type CMOSRTC struct {
	mu      sync.Mutex
	index   byte
	statusB byte
	statusC byte
}

func NewCMOSRTC() *CMOSRTC { return &CMOSRTC{statusB: 0x02} }

func (r *CMOSRTC) Select(val byte) { r.mu.Lock(); r.index = val & 0x7F; r.mu.Unlock() }

func bcd(v int, binaryMode bool) byte {
	if binaryMode {
		return byte(v)
	}
	return byte((v/10)<<4 | (v % 10))
}

func (r *CMOSRTC) Read() byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	binaryMode := r.statusB&0x04 != 0
	switch r.index {
	case 0x00:
		return bcd(now.Second(), binaryMode)
	case 0x02:
		return bcd(now.Minute(), binaryMode)
	case 0x04:
		return bcd(now.Hour(), binaryMode)
	case 0x06:
		return bcd(int(now.Weekday()+1), binaryMode)
	case 0x07:
		return bcd(now.Day(), binaryMode)
	case 0x08:
		return bcd(int(now.Month()), binaryMode)
	case 0x09:
		return bcd(now.Year()%100, binaryMode)
	case 0x0A:
		return 0x20 // divider running, UIP clear
	case 0x0B:
		return r.statusB
	case 0x0C:
		v := r.statusC
		r.statusC = 0
		return v
	case 0x0D:
		return 0x80 // valid CMOS RAM and time
	case 0x32:
		return bcd(now.Year()/100, binaryMode)
	default:
		return 0
	}
}

func (r *CMOSRTC) Write(val byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.index == 0x0B {
		r.statusB = val
	}
}
