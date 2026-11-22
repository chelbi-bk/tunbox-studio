package native

import "time"

const pitFreqHz = 1193182.0

// PIT8254 émule le canal 2 du timer 8254 (ports 0x42, 0x43 et 0x61)
// pour permettre à Linux de calibrer le TSC et le Local APIC Timer sans IRQ0.
type PIT8254 struct {
	port61     byte
	refreshBit byte
	count2     uint16
	writeLo    bool
	readLo     bool
	latched    uint16
	start2     time.Time
}

func NewPIT8254() *PIT8254 {
	return &PIT8254{
		writeLo: true,
		readLo:  true,
		start2:  time.Now(),
	}
}

func (p *PIT8254) elapsedTicks() int64 {
	return int64(time.Since(p.start2).Seconds() * pitFreqHz)
}

func (p *PIT8254) ReadPort61() byte {
	p.refreshBit ^= 0x10
	out2 := byte(0x00)
	if (p.port61 & 0x01) != 0 {
		target := int64(p.count2)
		if target == 0 {
			target = 65536
		}
		if p.elapsedTicks() >= target {
			out2 = 0x20
		}
	}
	return (p.port61 & 0x0F) | p.refreshBit | out2
}

func (p *PIT8254) WritePort61(val byte) {
	oldGate := p.port61 & 0x01
	newGate := val & 0x01
	p.port61 = val & 0x0F
	if oldGate == 0 && newGate == 1 {
		p.start2 = time.Now()
	}
}

func (p *PIT8254) WriteCommand(val byte) {
	ch := (val >> 6) & 0x03
	access := (val >> 4) & 0x03
	if ch == 2 {
		if access == 0 {
			// Counter latch command
			rem := int64(p.count2) - p.elapsedTicks()
			if rem < 0 {
				rem = 0
			}
			p.latched = uint16(rem)
			p.readLo = true
		} else {
			p.writeLo = true
			p.readLo = true
		}
	}
}

func (p *PIT8254) WriteChannel2(val byte) {
	if p.writeLo {
		p.count2 = (p.count2 & 0xFF00) | uint16(val)
		p.writeLo = false
	} else {
		p.count2 = (p.count2 & 0x00FF) | (uint16(val) << 8)
		p.writeLo = true
		p.start2 = time.Now()
	}
}

func (p *PIT8254) ReadChannel2() byte {
	rem := int64(p.count2) - p.elapsedTicks()
	if rem < 0 {
		rem = 0
	}
	cur := uint16(rem)
	if p.readLo {
		p.readLo = false
		return byte(cur & 0xFF)
	}
	p.readLo = true
	return byte((cur >> 8) & 0xFF)
}
