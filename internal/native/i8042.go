// Copyright (C) 2026 chelbi-bk (TunBox Studio 5.0 Kerkennah)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial

package native

import "sync"

// I8042 émule un contrôleur clavier/souris PS/2 matériel (ports 0x60 données, 0x64 statut/commande).
// Zéro PowerShell, zéro WMI : les scancodes sont lus directement par le noyau invité lors des VM-Exits.
type I8042 struct {
	mu      sync.Mutex
	kbdBuf  []byte
	auxBuf  []byte
	cmdByte byte
	lastCmd byte
}

func NewI8042() *I8042 {
	return &I8042{
		cmdByte: 0x45, // IRQ1 + translation PS/2 Set-1 activés
	}
}

// PushScancodes injecte une séquence d'octets PS/2 Set-1 dans la file clavier matérielle.
func (c *I8042) PushScancodes(codes []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.kbdBuf) > 1024 {
		c.kbdBuf = c.kbdBuf[len(c.kbdBuf)-512:]
	}
	c.kbdBuf = append(c.kbdBuf, codes...)
}

// PushMousePacket injecte un paquet PS/2 souris (3 octets : boutons, dx, dy).
func (c *I8042) PushMousePacket(buttons byte, dx, dy int8) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b0 := byte(0x08) | (buttons & 0x07)
	if dx < 0 {
		b0 |= 0x10
	}
	if dy < 0 {
		b0 |= 0x20
	}
	if len(c.auxBuf) > 512 {
		c.auxBuf = c.auxBuf[len(c.auxBuf)-256:]
	}
	c.auxBuf = append(c.auxBuf, b0, byte(dx), byte(dy))
}

func (c *I8042) ReadStatus() byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Bit 0: Output Buffer Full | Bit 2: System Flag | Bit 4: Keyboard unlocked | Bit 5: Aux data
	st := byte(0x14)
	if len(c.kbdBuf) > 0 {
		st |= 0x01
	} else if len(c.auxBuf) > 0 {
		st |= 0x21
	}
	return st
}

func (c *I8042) ReadData() byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.kbdBuf) > 0 {
		b := c.kbdBuf[0]
		c.kbdBuf = c.kbdBuf[1:]
		return b
	}
	if len(c.auxBuf) > 0 {
		b := c.auxBuf[0]
		c.auxBuf = c.auxBuf[1:]
		return b
	}
	return 0x00
}

func (c *I8042) WriteCommand(cmd byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastCmd = cmd
	switch cmd {
	case 0x20: // Read command byte
		c.kbdBuf = append([]byte{c.cmdByte}, c.kbdBuf...)
	case 0xAA: // Self-test OK
		c.kbdBuf = append([]byte{0x55}, c.kbdBuf...)
	case 0xAB: // Keyboard interface test OK
		c.kbdBuf = append([]byte{0x00}, c.kbdBuf...)
	case 0xA9: // Mouse interface test OK
		c.kbdBuf = append([]byte{0x00}, c.kbdBuf...)
	}
}

func (c *I8042) WriteData(val byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch c.lastCmd {
	case 0x60: // Write command byte
		c.cmdByte = val
		c.lastCmd = 0
	case 0xD4: // Write to AUX (PS/2 mouse) -> ACK
		c.auxBuf = append(c.auxBuf, 0xFA)
		c.lastCmd = 0
	default:
		// Commande directe vers clavier (ex: 0xFF reset, 0xED LEDs) -> ACK (0xFA)
		if val == 0xFF {
			c.kbdBuf = append(c.kbdBuf, 0xFA, 0xAA)
		} else {
			c.kbdBuf = append(c.kbdBuf, 0xFA)
		}
	}
}
