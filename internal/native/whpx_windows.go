//go:build windows

// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package native

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"
)

var (
	modWHPX     = syscall.NewLazyDLL("WinHvPlatform.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procWHvGetCapability               = modWHPX.NewProc("WHvGetCapability")
	procWHvCreatePartition             = modWHPX.NewProc("WHvCreatePartition")
	procWHvDeletePartition             = modWHPX.NewProc("WHvDeletePartition")
	procWHvSetPartitionProperty        = modWHPX.NewProc("WHvSetPartitionProperty")
	procWHvSetupPartition              = modWHPX.NewProc("WHvSetupPartition")
	procWHvMapGpaRange                 = modWHPX.NewProc("WHvMapGpaRange")
	procWHvUnmapGpaRange               = modWHPX.NewProc("WHvUnmapGpaRange")
	procWHvCreateVirtualProcessor      = modWHPX.NewProc("WHvCreateVirtualProcessor")
	procWHvDeleteVirtualProcessor      = modWHPX.NewProc("WHvDeleteVirtualProcessor")
	procWHvGetVirtualProcessorRegs     = modWHPX.NewProc("WHvGetVirtualProcessorRegisters")
	procWHvSetVirtualProcessorRegs     = modWHPX.NewProc("WHvSetVirtualProcessorRegisters")
	procWHvRunVirtualProcessor         = modWHPX.NewProc("WHvRunVirtualProcessor")

	procVirtualAlloc = modKernel32.NewProc("VirtualAlloc")
	procVirtualFree  = modKernel32.NewProc("VirtualFree")
)

const (
	whvCapHypervisorPresent = 0x00000000
	whvPropProcessorCount   = 0x00001FFF

	whvMapRead    = 0x00000001
	whvMapWrite   = 0x00000002
	whvMapExecute = 0x00000004
	whvMapRWX     = whvMapRead | whvMapWrite | whvMapExecute

	// WHV_REGISTER_NAME
	whvRegRax    = 0x00000000
	whvRegRsp    = 0x00000004
	whvRegRip    = 0x00000010
	whvRegRflags = 0x00000011
	whvRegEs     = 0x00000012
	whvRegCs     = 0x00000013
	whvRegSs     = 0x00000014
	whvRegDs     = 0x00000015

	// WHV_RUN_VP_EXIT_REASON
	whvExitNone             = 0x00000000
	whvExitMemoryAccess     = 0x00000001
	whvExitX64IoPortAccess  = 0x00000002
	whvExitUnrecoverable    = 0x00000004
	whvExitInvalidVpReg     = 0x00000005
	whvExitUnsupportedFeat  = 0x00000006
	whvExitX64Halt          = 0x00000008
	whvExitX64MsrAccess     = 0x00001000
	whvExitX64Cpuid         = 0x00001001
	whvExitException        = 0x00001002
	whvExitCanceled         = 0x00002001

	memCommitReserve = 0x3000
	memRelease       = 0x8000
	pageReadWrite    = 0x04
)

// whvRegValue correspond exactement à WHV_REGISTER_VALUE (16 octets).
type whvRegValue [16]byte

func setReg64(val uint64) whvRegValue {
	var r whvRegValue
	binary.LittleEndian.PutUint64(r[0:8], val)
	return r
}

func getReg64(r whvRegValue) uint64 {
	return binary.LittleEndian.Uint64(r[0:8])
}

func setSegmentReg(base uint64, limit uint32, selector uint16, attr uint16) whvRegValue {
	var r whvRegValue
	binary.LittleEndian.PutUint64(r[0:8], base)
	binary.LittleEndian.PutUint32(r[8:12], limit)
	binary.LittleEndian.PutUint16(r[12:14], selector)
	binary.LittleEndian.PutUint16(r[14:16], attr)
	return r
}

func hrErr(op string, r1 uintptr) error {
	hr := int32(r1)
	if hr < 0 {
		return fmt.Errorf("%s échoué (HRESULT 0x%08X)", op, uint32(hr))
	}
	return nil
}

// CheckCapability interroge directement WinHvPlatform.dll pour vérifier si WHPX est actif.
func CheckCapability() Capability {
	capRes := Capability{
		Engine:     "TunCore Native WHPX (WinHvPlatform.dll)",
		EnableHint: `dism /online /enable-feature /featurename:HypervisorPlatform /all`,
	}

	if err := modWHPX.Load(); err != nil {
		capRes.Message = "WinHvPlatform.dll mouch mawjouda 3al Windows hedha. Activi 'Plateforme d'hyperviseur Windows' w redemarri el PC."
		return capRes
	}

	var capBuf uint64
	var written uint32
	r1, _, _ := procWHvGetCapability.Call(
		uintptr(whvCapHypervisorPresent),
		uintptr(unsafe.Pointer(&capBuf)),
		uintptr(unsafe.Sizeof(capBuf)),
		uintptr(unsafe.Pointer(&written)),
	)
	if int32(r1) < 0 {
		capRes.Message = fmt.Sprintf("WHvGetCapability rajja3 erreur (0x%08X). Thabbet elli virtualisation BIOS (VT-x/AMD-V) activée.", uint32(r1))
		return capRes
	}

	present := (capBuf & 0xFFFFFFFF) != 0
	capRes.HypervisorPresent = present
	capRes.Supported = present
	if present {
		capRes.Message = "MRIGUEL ! Moteur natif WHPX (VT-x/AMD-V) activé w 7adher 100% bla QEMU."
	} else {
		capRes.Message = "WHPX mouch activé fil Windows ! Activi 'Plateforme d'hyperviseur Windows' (walla commande DISM) w redemarri el PC bech terba7 vitesse x5 à x10."
	}
	return capRes
}

// RunNativeGuest exécute un payload x86 directement sur le processeur physique via WinHvPlatform.dll (0% QEMU).
// Si binPath est vide, exécute le benchmark natif intégré TunCore.
func RunNativeGuest(iterations uint32, binPath string) RunResult {
	res := RunResult{
		Engine:     "TunCore Native WHPX (WinHvPlatform.dll)",
		Iterations: iterations,
	}

	capInfo := CheckCapability()
	if !capInfo.Supported {
		res.Error = capInfo.Message
		return res
	}

	var guestCode []byte
	if binPath != "" {
		data, err := os.ReadFile(binPath)
		if err != nil {
			res.Error = fmt.Sprintf("ma najjamtech na9ra el binaire '%s': %v", binPath, err)
			return res
		}
		if len(data) == 0 || len(data) > 512*1024 {
			res.Error = "taille mta3 el binaire ghalta (lazem bin 1 octet w 512 Ko)"
			return res
		}
		guestCode = data
		res.GuestSource = binPath
	} else {
		if iterations == 0 {
			iterations = 5000000
		}
		res.Iterations = iterations
		msg := fmt.Sprintf(
			"=== TunCore Native WHPX v4.0 ===\r\nMar7ba men west el vCPU el natif (100%% bla QEMU)!\r\nCalcul materiel (%d cycles) kmel mriguel!\r\n",
			iterations,
		)
		guestCode = BuildDemoPayload(iterations, msg)
		res.GuestSource = "Benchmark natif TunCore x86"
	}

	startTime := time.Now()

	// 1. Créer la partition matérielle WHPX
	var partition uintptr
	r1, _, _ := procWHvCreatePartition.Call(uintptr(unsafe.Pointer(&partition)))
	if err := hrErr("WHvCreatePartition", r1); err != nil {
		res.Error = err.Error()
		return res
	}
	defer procWHvDeletePartition.Call(partition)

	// 2. Définir 1 vCPU
	var procCount uint32 = 1
	r1, _, _ = procWHvSetPartitionProperty.Call(
		partition,
		uintptr(whvPropProcessorCount),
		uintptr(unsafe.Pointer(&procCount)),
		uintptr(unsafe.Sizeof(procCount)),
	)
	if err := hrErr("WHvSetPartitionProperty(ProcessorCount)", r1); err != nil {
		res.Error = err.Error()
		return res
	}

	// 3. Initialiser la partition
	r1, _, _ = procWHvSetupPartition.Call(partition)
	if err := hrErr("WHvSetupPartition", r1); err != nil {
		res.Error = err.Error()
		return res
	}

	// 4. Allouer 1 Mo de RAM physique invitée alignée sur page via VirtualAlloc
	const guestMemSize = 1024 * 1024
	memAddr, _, allocErr := procVirtualAlloc.Call(0, guestMemSize, memCommitReserve, pageReadWrite)
	if memAddr == 0 {
		res.Error = fmt.Sprintf("VirtualAlloc échoué: %v", allocErr)
		return res
	}
	defer procVirtualFree.Call(memAddr, 0, memRelease)

	// Copier le code invité à l'adresse physique 0x1000
	guestMem := unsafe.Slice((*byte)(unsafe.Pointer(memAddr)), guestMemSize)
	copy(guestMem[0x1000:], guestCode)

	// 5. Mapper la mémoire dans l'espace physique invité (GPA 0x0 .. 1 Mo)
	r1, _, _ = procWHvMapGpaRange.Call(
		partition,
		memAddr,
		0,
		guestMemSize,
		whvMapRWX,
	)
	if err := hrErr("WHvMapGpaRange", r1); err != nil {
		res.Error = err.Error()
		return res
	}
	defer procWHvUnmapGpaRange.Call(partition, 0, guestMemSize)

	// 6. Créer le processeur virtuel vCPU #0
	r1, _, _ = procWHvCreateVirtualProcessor.Call(partition, 0, 0)
	if err := hrErr("WHvCreateVirtualProcessor", r1); err != nil {
		res.Error = err.Error()
		return res
	}
	defer procWHvDeleteVirtualProcessor.Call(partition, 0)

	// 7. Initialiser les registres en mode réel propre (CS/DS/ES/SS base=0, RIP=0x1000, RSP=0xF000)
	regNames := []uint32{
		whvRegCs, whvRegDs, whvRegEs, whvRegSs,
		whvRegRip, whvRegRsp, whvRegRflags, whvRegRax,
	}
	regValues := []whvRegValue{
		setSegmentReg(0, 0xFFFF, 0, 0x009B),
		setSegmentReg(0, 0xFFFF, 0, 0x0093),
		setSegmentReg(0, 0xFFFF, 0, 0x0093),
		setSegmentReg(0, 0xFFFF, 0, 0x0093),
		setReg64(0x1000),
		setReg64(0xF000),
		setReg64(0x0002),
		setReg64(0),
	}
	r1, _, _ = procWHvSetVirtualProcessorRegs.Call(
		partition,
		0,
		uintptr(unsafe.Pointer(&regNames[0])),
		uintptr(len(regNames)),
		uintptr(unsafe.Pointer(&regValues[0])),
	)
	if err := hrErr("WHvSetVirtualProcessorRegisters", r1); err != nil {
		res.Error = err.Error()
		return res
	}

	// 8. Boucle VM-Exit native (interception port série COM1 0x3F8 et HLT)
	var exitCtx [256]byte
	var serialBuf bytes.Buffer
	var exits uint64

	const maxExits = 65536
	for exits < maxExits {
		r1, _, _ = procWHvRunVirtualProcessor.Call(
			partition,
			0,
			uintptr(unsafe.Pointer(&exitCtx[0])),
			uintptr(len(exitCtx)),
		)
		if err := hrErr("WHvRunVirtualProcessor", r1); err != nil {
			res.Error = err.Error()
			return res
		}
		exits++

		reason := binary.LittleEndian.Uint32(exitCtx[0:4])
		instLen := uint64(exitCtx[10] & 0x0F)
		vpRip := binary.LittleEndian.Uint64(exitCtx[32:40])

		switch reason {
		case whvExitX64Halt:
			res.ExitReason = "HLT (Wou9ouf normal)"
			res.Success = true
			goto done

		case whvExitX64IoPortAccess:
			// WHV_X64_IO_PORT_ACCESS_CONTEXT démarre à l'offset 48 :
			// +0 InstructionByteCount (1), +1 Reserved (3), +4 InstructionBytes (16)
			// +20 (abs 68) AccessInfo (4), +24 (abs 72) PortNumber (2), +32 (abs 80) Rax (8)
			accessInfo := binary.LittleEndian.Uint32(exitCtx[68:72])
			portNum := binary.LittleEndian.Uint16(exitCtx[72:74])
			isWrite := (accessInfo & 0x01) != 0
			raxVal := binary.LittleEndian.Uint64(exitCtx[80:88])

			if isWrite && (portNum == 0x3F8 || portNum == 0xE9) {
				serialBuf.WriteByte(byte(raxVal & 0xFF))
			}

			// Avancer RIP après l'instruction OUT/IN
			if instLen == 0 {
				instLen = 1
			}
			nextNames := []uint32{whvRegRip}
			nextVals := []whvRegValue{setReg64(vpRip + instLen)}
			r1, _, _ = procWHvSetVirtualProcessorRegs.Call(
				partition,
				0,
				uintptr(unsafe.Pointer(&nextNames[0])),
				1,
				uintptr(unsafe.Pointer(&nextVals[0])),
			)
			if err := hrErr("AdvanceRIP", r1); err != nil {
				res.Error = err.Error()
				return res
			}

		case whvExitMemoryAccess:
			res.ExitReason = "MMIO / MemoryAccess"
			res.Error = fmt.Sprintf("sortie mémoire non gérée à RIP=0x%X", vpRip)
			goto done

		case whvExitUnrecoverable:
			res.ExitReason = "UnrecoverableException (Triple Fault)"
			res.Error = fmt.Sprintf("triple fault du code invité à RIP=0x%X", vpRip)
			goto done

		default:
			res.ExitReason = fmt.Sprintf("ExitReason 0x%X", reason)
			res.Error = fmt.Sprintf("sortie vCPU inattendue (0x%X) à RIP=0x%X", reason, vpRip)
			goto done
		}
	}

	res.Error = "limite de VM-exits atteinte (boucle infinie dans le code invité)"

done:
	elapsed := time.Since(startTime)
	// Lire la valeur finale de RAX
	outName := []uint32{whvRegRax}
	outVal := make([]whvRegValue, 1)
	if r1, _, _ := procWHvGetVirtualProcessorRegs.Call(
		partition,
		0,
		uintptr(unsafe.Pointer(&outName[0])),
		1,
		uintptr(unsafe.Pointer(&outVal[0])),
	); int32(r1) >= 0 {
		res.ResultRAX = getReg64(outVal[0])
	}

	res.ExitCount = exits
	res.ElapsedMs = float64(elapsed.Microseconds()) / 1000.0
	if res.Success && res.Iterations > 0 && elapsed.Seconds() > 0 {
		// 3 instructions par itération (inc, dec, jnz)
		res.ThroughputMHz = (float64(res.Iterations) * 3.0) / elapsed.Seconds() / 1e6
	}
	res.SerialOutput = serialBuf.String()
	return res
}
