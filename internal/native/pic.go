// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package native

import "sync"

// PIC8259 models the legacy master/slave 8259A pair used by x86 guests.
type PIC8259 struct {
	mu         sync.Mutex
	masterIMR  byte
	slaveIMR   byte
	masterIRR  byte
	slaveIRR   byte
	masterISR  byte
	slaveISR   byte
	masterVec  byte
	slaveVec   byte
	initMaster bool
	initSlave  bool
	icwStepM   byte
	icwStepS   byte
}

func NewPIC8259() *PIC8259 {
	return &PIC8259{masterIMR: 0xFF, slaveIMR: 0xFF, masterVec: 0x20, slaveVec: 0x28}
}

func (p *PIC8259) ReadPort(port uint16) byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch port {
	case 0x20:
		return p.masterIRR
	case 0x21:
		return p.masterIMR
	case 0xA0:
		return p.slaveIRR
	case 0xA1:
		return p.slaveIMR
	default:
		return 0xFF
	}
}

func (p *PIC8259) writeCommand(slave bool, val byte) {
	if val&0x10 != 0 {
		if slave {
			p.initSlave = true
			p.icwStepS = 2
			p.slaveIRR, p.slaveISR = 0, 0
		} else {
			p.initMaster = true
			p.icwStepM = 2
			p.masterIRR, p.masterISR = 0, 0
		}
		return
	}
	// OCW2 non-specific EOI.
	if val&0x20 != 0 {
		if slave {
			p.slaveISR = 0
		} else {
			p.masterISR = 0
		}
	}
}

func (p *PIC8259) WritePort(port uint16, val byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch port {
	case 0x20:
		p.writeCommand(false, val)
	case 0x21:
		if p.initMaster {
			switch p.icwStepM {
			case 2:
				p.masterVec = val & 0xF8
				p.icwStepM = 3
			case 3:
				p.icwStepM = 4
			case 4:
				p.icwStepM = 5
			default:
				p.initMaster = false
				p.icwStepM = 0
				p.masterIMR = val
			}
		} else {
			p.masterIMR = val
		}
	case 0xA0:
		p.writeCommand(true, val)
	case 0xA1:
		if p.initSlave {
			switch p.icwStepS {
			case 2:
				p.slaveVec = val & 0xF8
				p.icwStepS = 3
			case 3:
				p.icwStepS = 4
			case 4:
				p.icwStepS = 5
			default:
				p.initSlave = false
				p.icwStepS = 0
				p.slaveIMR = val
			}
		} else {
			p.slaveIMR = val
		}
	}
}

// RaiseIRQ records a hardware IRQ edge. IRQ 0-7 are master, 8-15 are slave.
func (p *PIC8259) RaiseIRQ(irq byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if irq < 8 {
		p.masterIRR |= 1 << irq
	} else if irq < 16 {
		p.slaveIRR |= 1 << (irq - 8)
		p.masterIRR |= 1 << 2
	}
}

// NextVector acknowledges the highest-priority unmasked pending IRQ.
func (p *PIC8259) NextVector() (byte, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for irq := byte(0); irq < 8; irq++ {
		if p.masterIRR&(1<<irq) != 0 && p.masterIMR&(1<<irq) == 0 {
			p.masterIRR &^= 1 << irq
			p.masterISR |= 1 << irq
			if irq == 2 {
				for sub := byte(0); sub < 8; sub++ {
					if p.slaveIRR&(1<<sub) != 0 && p.slaveIMR&(1<<sub) == 0 {
						p.slaveIRR &^= 1 << sub
						p.slaveISR |= 1 << sub
						return p.slaveVec + sub, true
					}
				}
				p.masterISR &^= 1 << irq
				continue
			}
			return p.masterVec + irq, true
		}
	}
	return 0, false
}
