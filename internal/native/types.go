// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package native

import "encoding/binary"

// Capability décrit la disponibilité du moteur natif matériel (WHPX).
type Capability struct {
	Supported         bool   `json:"supported"`
	Engine            string `json:"engine"`
	HypervisorPresent bool   `json:"hypervisor_present"`
	Message           string `json:"message"`
	EnableHint        string `json:"enable_hint"`
}

// RunResult retourne les métriques et la sortie console d'une exécution native TunCore.
type RunResult struct {
	Success       bool    `json:"success"`
	Engine        string  `json:"engine"`
	GuestSource   string  `json:"guest_source"`
	Iterations    uint32  `json:"iterations"`
	ResultRAX     uint64  `json:"result_rax"`
	ExitCount     uint64  `json:"exit_count"`
	ElapsedMs     float64 `json:"elapsed_ms"`
	ThroughputMHz float64 `json:"throughput_mips"`
	SerialOutput  string  `json:"serial_output"`
	ExitReason    string  `json:"exit_reason"`
	Error         string  `json:"error,omitempty"`
}

// BuildDemoPayload assemble en pur Go un programme invité x86 (mode réel 16-bit avec préfixes 32-bit)
// qui exécute N itérations de calcul directement sur le processeur matériel via VT-x/AMD-V,
// écrit un message sur le port série COM1 (0x3F8), restaure RAX puis arrête le vCPU avec HLT.
func BuildDemoPayload(iterations uint32, message string) []byte {
	if iterations == 0 {
		iterations = 5000000
	}
	code := make([]byte, 0, 64+len(message))

	// mov ecx, iterations (66 B9 <u32>)
	code = append(code, 0x66, 0xB9, 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(code[2:6], iterations)

	// xor eax, eax (66 31 C0)
	code = append(code, 0x66, 0x31, 0xC0)

	// Boucle de calcul natif sur le silicium :
	// inc eax (66 40) ; dec ecx (66 49) ; jnz -6 (75 FA)
	code = append(code, 0x66, 0x40)
	code = append(code, 0x66, 0x49)
	code = append(code, 0x75, 0xFA)

	// Sauvegarder EAX sur la pile avant lodsb
	// push eax (66 50)
	code = append(code, 0x66, 0x50)

	// mov dx, 0x03F8 (port série COM1)
	code = append(code, 0xBA, 0xF8, 0x03)

	// mov si, msg_addr (patché après HLT)
	siPatchIdx := len(code) + 1
	code = append(code, 0xBE, 0x00, 0x00)

	// Boucle d'affichage série :
	// lodsb (AC) ; or al, al (08 C0) ; jz +3 (74 03) ; out dx, al (EE) ; jmp -8 (EB F8)
	code = append(code, 0xAC)
	code = append(code, 0x08, 0xC0)
	code = append(code, 0x74, 0x03)
	code = append(code, 0xEE)
	code = append(code, 0xEB, 0xF8)

	// Restaurer EAX (= iterations) avant HLT
	// pop eax (66 58)
	code = append(code, 0x66, 0x58)

	// hlt (F4)
	code = append(code, 0xF4)

	// Chaîne ASCII terminée par 0 placée juste après HLT
	msgAddr := uint16(0x1000 + len(code))
	binary.LittleEndian.PutUint16(code[siPatchIdx:siPatchIdx+2], msgAddr)
	code = append(code, []byte(message)...)
	code = append(code, 0x00)

	return code
}
