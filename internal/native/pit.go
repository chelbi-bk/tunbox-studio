// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package native

import (
	"sync"
	"time"
)

const pitFreqHz = 1193182.0

type pitChannel struct {
	count       uint16
	reload      uint16
	mode        byte
	access      byte
	writeLow    bool
	readLow     bool
	latched     uint16
	latchedRead bool
	start       time.Time
	configured  bool
}

// PIT8254 models the timer channels needed by Linux:
// channel 0 (IRQ0 system timer), channel 2 (speaker/PIT calibration), and port 0x61.
type PIT8254 struct {
	mu         sync.Mutex
	port61     byte
	refreshBit byte
	channels   [3]pitChannel
}

func NewPIT8254() *PIT8254 {
	now := time.Now()
	p := &PIT8254{}
	for i := range p.channels {
		p.channels[i].access = 3
		p.channels[i].readLow = true
		p.channels[i].writeLow = true
		p.channels[i].start = now
	}
	return p
}

func pitTicksSince(start time.Time) int64 {
	return int64(time.Since(start).Seconds() * pitFreqHz)
}

func (p *PIT8254) currentCount(ch *pitChannel) uint16 {
	if ch.reload == 0 {
		return 0
	}
	ticks := pitTicksSince(ch.start)
	period := int64(ch.reload)
	if ch.mode == 2 || ch.mode == 3 {
		rem := ticks % period
		if rem == 0 {
			return ch.reload
		}
		return uint16(period - rem)
	}
	if ticks >= period {
		return 0
	}
	return uint16(period - ticks)
}

func (p *PIT8254) ReadPort61() byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.refreshBit ^= 0x10
	out2 := byte(0)
	if p.port61&0x01 != 0 && p.channels[2].reload != 0 && p.currentCount(&p.channels[2]) == 0 {
		out2 = 0x20
	}
	return (p.port61 & 0x0F) | p.refreshBit | out2
}

func (p *PIT8254) WritePort61(val byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	oldGate := p.port61 & 0x01
	newGate := val & 0x01
	p.port61 = val & 0x0F
	if oldGate == 0 && newGate != 0 {
		p.channels[2].start = time.Now()
	}
}

func (p *PIT8254) WriteCommand(val byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ch := int((val >> 6) & 0x03)
	if ch > 2 {
		return
	}
	access := (val >> 4) & 0x03
	channel := &p.channels[ch]
	channel.mode = (val >> 1) & 0x07
	if channel.mode > 5 {
		channel.mode &= 0x03
	}
	if access == 0 {
		channel.latched = p.currentCount(channel)
		channel.latchedRead = true
		channel.readLow = true
		return
	}
	channel.access = access
	channel.writeLow = access != 2
	channel.readLow = access != 2
	channel.configured = false
}

func (p *PIT8254) writeChannel(index int, val byte) {
	channel := &p.channels[index]
	switch channel.access {
	case 1:
		channel.reload = (channel.reload & 0xFF00) | uint16(val)
		channel.count = channel.reload
		channel.configured = true
		channel.start = time.Now()
	case 2:
		channel.reload = (channel.reload & 0x00FF) | (uint16(val) << 8)
		channel.count = channel.reload
		channel.configured = true
		channel.start = time.Now()
	default:
		if channel.writeLow {
			channel.reload = (channel.reload & 0xFF00) | uint16(val)
			channel.writeLow = false
		} else {
			channel.reload = (channel.reload & 0x00FF) | (uint16(val) << 8)
			channel.count = channel.reload
			channel.writeLow = true
			channel.configured = true
			channel.start = time.Now()
		}
	}
}

func (p *PIT8254) WriteChannel0(val byte) { p.mu.Lock(); defer p.mu.Unlock(); p.writeChannel(0, val) }
func (p *PIT8254) WriteChannel2(val byte) { p.mu.Lock(); defer p.mu.Unlock(); p.writeChannel(2, val) }

func (p *PIT8254) readChannel(index int) byte {
	channel := &p.channels[index]
	cur := p.currentCount(channel)
	if channel.latchedRead {
		cur = channel.latched
	}
	if channel.readLow {
		channel.readLow = false
		return byte(cur)
	}
	channel.readLow = true
	channel.latchedRead = false
	return byte(cur >> 8)
}

func (p *PIT8254) ReadChannel0() byte { p.mu.Lock(); defer p.mu.Unlock(); return p.readChannel(0) }
func (p *PIT8254) ReadChannel2() byte { p.mu.Lock(); defer p.mu.Unlock(); return p.readChannel(2) }

// ConsumeChannel0Tick reports one periodic IRQ0 edge after Linux programmed channel 0.
func (p *PIT8254) ConsumeChannel0Tick() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	ch := &p.channels[0]
	if !ch.configured || ch.reload == 0 || (ch.mode != 2 && ch.mode != 3) {
		return false
	}
	period := int64(ch.reload)
	if pitTicksSince(ch.start) < period {
		return false
	}
	ch.start = time.Now()
	return true
}

func (p *PIT8254) Channel0Configured() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.channels[0].configured && p.channels[0].reload != 0
}
