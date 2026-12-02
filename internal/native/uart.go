// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package native

import (
	"sync"
)

// UART8250 émule un contrôleur série 16550A standard sur les ports 0x3F8..0x3FF (COM1).
// Il gère la sortie temps réel (TX) et l'entrée clavier interactive (RX) pour Linux.
type UART8250 struct {
	mu      sync.Mutex
	ier     byte
	lcr     byte
	mcr     byte
	scr     byte
	dll     byte
	dlm     byte
	rxQueue []byte
	onTx    func(byte)
}

func NewUART8250(onTx func(byte)) *UART8250 {
	return &UART8250{
		dll:  0x01, // 115200 baud
		lcr:  0x03, // 8N1
		onTx: onTx,
	}
}

// PushInput injecte des caractères (clavier utilisateur) dans la file RX de COM1.
func (u *UART8250) PushInput(data []byte) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.rxQueue = append(u.rxQueue, data...)
}

func (u *UART8250) ReadPort(offset uint16) byte {
	u.mu.Lock()
	defer u.mu.Unlock()

	dlab := (u.lcr & 0x80) != 0
	switch offset {
	case 0: // RBR ou DLL
		if dlab {
			return u.dll
		}
		if len(u.rxQueue) > 0 {
			b := u.rxQueue[0]
			u.rxQueue = u.rxQueue[1:]
			return b
		}
		return 0x00
	case 1: // IER ou DLM
		if dlab {
			return u.dlm
		}
		return u.ier
	case 2: // IIR (Interrupt Identification Register)
		// Bit 0 = 0 signifie qu'une interruption est en attente.
		// Priorité : RX Data Available (0x04) puis TX Holding Empty (0x02).
		if len(u.rxQueue) > 0 && (u.ier&0x01) != 0 {
			return 0xC4 // FIFO enabled + RDA
		}
		if (u.ier & 0x02) != 0 {
			return 0xC2 // FIFO enabled + THRE
		}
		return 0xC1 // FIFO enabled + No interrupt pending
	case 3: // LCR
		return u.lcr
	case 4: // MCR
		return u.mcr
	case 5: // LSR (Line Status Register)
		// 0x60 = THRE (bit 5) | TEMT (bit 6) -> toujours prêt à émettre
		lsr := byte(0x60)
		if len(u.rxQueue) > 0 {
			lsr |= 0x01 // DR (Data Ready)
		}
		return lsr
	case 6: // MSR (Modem Status Register) -> DCD | DSR | CTS
		return 0xB0
	case 7: // SCR (Scratch)
		return u.scr
	default:
		return 0xFF
	}
}

func (u *UART8250) WritePort(offset uint16, val byte) {
	u.mu.Lock()
	dlab := (u.lcr & 0x80) != 0
	var txByte byte
	var emit bool

	switch offset {
	case 0: // THR ou DLL
		if dlab {
			u.dll = val
		} else {
			txByte = val
			emit = true
		}
	case 1: // IER ou DLM
		if dlab {
			u.dlm = val
		} else {
			u.ier = val & 0x0F
		}
	case 2: // FCR (FIFO Control)
		if (val & 0x02) != 0 {
			u.rxQueue = nil
		}
	case 3: // LCR
		u.lcr = val
	case 4: // MCR
		u.mcr = val
	case 7: // SCR
		u.scr = val
	}
	cb := u.onTx
	u.mu.Unlock()

	if emit && cb != nil {
		cb(txByte)
	}
}
