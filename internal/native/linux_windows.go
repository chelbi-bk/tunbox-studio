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
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

var (
	procWHvCancelRunVirtualProcessor = modWHPX.NewProc("WHvCancelRunVirtualProcessor")
	procWHvRequestInterrupt          = modWHPX.NewProc("WHvRequestInterrupt")
)

const (
	whvPropLocalApicEmulationMode = 0x00001005
	whvLocalApicModeXApic         = 1

	// Registres supplémentaires x86_64 pour boot Linux 32-bit -> 64-bit
	whvRegRcx  = 0x00000001
	whvRegRdx  = 0x00000002
	whvRegRbx  = 0x00000003
	whvRegRbp  = 0x00000005
	whvRegRsi  = 0x00000006
	whvRegRdi  = 0x00000007
	whvRegFs   = 0x00000016
	whvRegGs   = 0x00000017
	whvRegLdtr = 0x00000018
	whvRegTr   = 0x00000019
	whvRegIdtr = 0x0000001A
	whvRegGdtr = 0x0000001B
	whvRegCr0  = 0x0000001C
	whvRegCr3  = 0x0000001E
	whvRegCr4  = 0x0000001F
	whvRegEfer = 0x00002001

	// Adresses physiques invitées (Linux Boot Protocol)
	guestGDTAddr        = 0x00000500
	guestBootParamsAddr = 0x00007000
	guestCmdlineAddr    = 0x00020000
	guestStackAddr      = 0x00090000
	guestKernelAddr     = 0x00100000
)

func setTableReg(base uint64, limit uint16) whvRegValue {
	var r whvRegValue
	binary.LittleEndian.PutUint16(r[6:8], limit)
	binary.LittleEndian.PutUint64(r[8:16], base)
	return r
}

type linuxVMInstance struct {
	mu        sync.Mutex
	running   bool
	stopping  atomic.Bool
	partition uintptr
	uart      *UART8250
	pit       *PIT8254
	pic       *PIC8259
	rtc       *CMOSRTC
	i8042     *I8042
	fb        *FramebufferDevice
	vblk      *VirtioBlkDevice
	outBuf    bytes.Buffer
	cfg       LinuxBootConfig
	startTime time.Time
	exits     atomic.Uint64
	lastErr   string
	doneCh    chan struct{}
}

var (
	activeLinuxMu sync.Mutex
	activeLinux   *linuxVMInstance
)

func (l *linuxVMInstance) appendOutput(b byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.outBuf.Len() > 256*1024 {
		// Conserver les 192 derniers Ko
		tail := append([]byte(nil), l.outBuf.Bytes()[64*1024:]...)
		l.outBuf.Reset()
		l.outBuf.Write(tail)
	}
	l.outBuf.WriteByte(b)
}

func (l *linuxVMInstance) appendLine(line string) {
	for i := 0; i < len(line); i++ {
		l.appendOutput(line[i])
	}
	l.appendOutput('\n')
}

// StartLinuxVM démarre un vrai noyau Linux bzImage + initramfs 100% nativement sur WHPX (0% QEMU).
func StartLinuxVM(cfg LinuxBootConfig) error {
	activeLinuxMu.Lock()
	if activeLinux != nil && activeLinux.running {
		activeLinuxMu.Unlock()
		return fmt.Errorf("une VM Linux native TunCore tourne déjà — wa99efha 9bal (Wa99ef)")
	}
	activeLinuxMu.Unlock()

	capInfo := CheckCapability()
	if !capInfo.Supported {
		return fmt.Errorf("%s", capInfo.Message)
	}

	assets := GetLinuxAssets()
	cfg.KernelPath = strings.Trim(strings.TrimSpace(cfg.KernelPath), "\"")
	cfg.InitramfsPath = strings.Trim(strings.TrimSpace(cfg.InitramfsPath), "\"")
	if cfg.KernelPath == "" {
		cfg.KernelPath = assets.KernelPath
	}
	if cfg.InitramfsPath == "" && assets.InitramfsReady {
		cfg.InitramfsPath = assets.InitramfsPath
	}
	if cfg.MemoryMB < 128 {
		cfg.MemoryMB = 256
	}
	if cfg.MemoryMB > 2048 {
		cfg.MemoryMB = 2048
	}
	if strings.TrimSpace(cfg.Cmdline) == "" {
		cfg.Cmdline = DefaultLinuxCmdline
	}
	if cfg.InjectShell && !strings.Contains(cfg.Cmdline, "rdinit=") {
		cfg.Cmdline += " rdinit=/tunbox-init"
	}

	bzImage, err := os.ReadFile(cfg.KernelPath)
	if err != nil {
		return fmt.Errorf("impossible de lire le noyau '%s' (télécharge Alpine Linux d'abord): %w", cfg.KernelPath, err)
	}
	if len(bzImage) < 0x260 || binary.LittleEndian.Uint32(bzImage[0x202:0x206]) != 0x53726448 {
		return fmt.Errorf("'%s' n'est pas un noyau Linux bzImage valide (signature HdrS absente)", cfg.KernelPath)
	}

	var initrd []byte
	if cfg.InitramfsPath != "" {
		rawInitrd, rerr := os.ReadFile(cfg.InitramfsPath)
		if rerr != nil {
			return fmt.Errorf("impossible de lire initramfs '%s': %w", cfg.InitramfsPath, rerr)
		}
		initrd = CombineInitramfs(rawInitrd, cfg.InjectShell)
	}

	inst := &linuxVMInstance{
		running:   true,
		pit:       NewPIT8254(),
		pic:       NewPIC8259(),
		rtc:       NewCMOSRTC(),
		i8042:     NewI8042(),
		cfg:       cfg,
		startTime: time.Now(),
		doneCh:    make(chan struct{}),
	}
	inst.uart = NewUART8250(func(b byte) {
		inst.appendOutput(b)
	})

	activeLinuxMu.Lock()
	activeLinux = inst
	activeLinuxMu.Unlock()

	go inst.run(bzImage, initrd)
	return nil
}

// StopLinuxVM arrête proprement la VM Linux native en cours.
func StopLinuxVM() error {
	activeLinuxMu.Lock()
	inst := activeLinux
	activeLinuxMu.Unlock()

	if inst == nil || !inst.running {
		return fmt.Errorf("aucune VM Linux native n'est en cours d'exécution")
	}
	inst.stopping.Store(true)
	if inst.partition != 0 {
		procWHvCancelRunVirtualProcessor.Call(inst.partition, 0, 0)
	}
	select {
	case <-inst.doneCh:
	case <-time.After(2 * time.Second):
	}
	return nil
}

// SendLinuxInput envoie du texte (commande + Entrée) sur le port série COM1 de la VM Linux.
func SendLinuxInput(text string) error {
	activeLinuxMu.Lock()
	inst := activeLinux
	activeLinuxMu.Unlock()

	if inst == nil || !inst.running {
		return fmt.Errorf("la VM Linux native est arrêtée")
	}
	inst.uart.PushInput([]byte(text))
	inst.requestIRQ(0x24) // IRQ 4 (COM1 UART)
	return nil
}

type whvInterruptControl struct {
	Control     uint64
	Destination uint32
	Vector      uint32
}

func (l *linuxVMInstance) requestIRQ(vector uint32) {
	if l == nil || l.partition == 0 || l.stopping.Load() {
		return
	}
	ctrl := whvInterruptControl{
		Control:     0, // Fixed, Physical, Edge-triggered
		Destination: 0, // vCPU 0
		Vector:      vector,
	}
	procWHvRequestInterrupt.Call(
		l.partition,
		uintptr(unsafe.Pointer(&ctrl)),
		uintptr(unsafe.Sizeof(ctrl)),
	)
}

func getActiveFramebuffer() *FramebufferDevice {
	activeLinuxMu.Lock()
	inst := activeLinux
	activeLinuxMu.Unlock()
	if inst == nil || !inst.running {
		return nil
	}
	return inst.fb
}

// SendLinuxScancodes injecte des scancodes PS/2 Set-1 directement dans le contrôleur i8042 matériel.
func SendLinuxScancodes(codes []byte) error {
	activeLinuxMu.Lock()
	inst := activeLinux
	activeLinuxMu.Unlock()
	if inst == nil || !inst.running || inst.i8042 == nil {
		return fmt.Errorf("la VM Linux native est arrêtée")
	}
	inst.i8042.PushScancodes(codes)
	// Wake a guest waiting in an interrupt-driven keyboard driver.
	inst.requestIRQ(0x21) // IRQ 1
	return nil
}

// SendLinuxMouse injecte un mouvement/clic souris PS/2 dans le contrôleur i8042 matériel.
func SendLinuxMouse(buttons byte, dx, dy int8) error {
	activeLinuxMu.Lock()
	inst := activeLinux
	activeLinuxMu.Unlock()
	if inst == nil || !inst.running || inst.i8042 == nil {
		return fmt.Errorf("la VM Linux native est arrêtée")
	}
	inst.i8042.PushMousePacket(buttons, dx, dy)
	// Wake a guest waiting for PS/2 auxiliary input.
	inst.requestIRQ(0x2C) // IRQ 12
	return nil
}

// GetLinuxStatus retourne l'état et la sortie console accumulée de la VM Linux native.
func GetLinuxStatus() LinuxStatus {
	activeLinuxMu.Lock()
	inst := activeLinux
	activeLinuxMu.Unlock()

	st := LinuxStatus{
		Engine: "TunCore Native Linux WHPX (0% QEMU)",
	}
	if inst == nil {
		return st
	}
	inst.mu.Lock()
	defer inst.mu.Unlock()
	st.Running = inst.running
	st.KernelPath = inst.cfg.KernelPath
	st.MemoryMB = inst.cfg.MemoryMB
	st.ExitCount = inst.exits.Load()
	if inst.running {
		st.UptimeSec = time.Since(inst.startTime).Seconds()
	}
	st.Output = inst.outBuf.String()
	st.LastError = inst.lastErr
	return st
}

func writeE820Entry(bp []byte, idx int, addr, size uint64, typ uint32) {
	off := 0x2D0 + idx*20
	binary.LittleEndian.PutUint64(bp[off:off+8], addr)
	binary.LittleEndian.PutUint64(bp[off+8:off+16], size)
	binary.LittleEndian.PutUint32(bp[off+16:off+20], typ)
}

func (l *linuxVMInstance) failRun(msg string) {
	l.mu.Lock()
	l.lastErr = msg
	l.mu.Unlock()
	l.appendLine("\n[TunCore GHALTA] " + msg)
}

func (l *linuxVMInstance) run(bzImage, initrd []byte) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer func() {
		l.mu.Lock()
		l.running = false
		l.mu.Unlock()
		close(l.doneCh)
	}()

	l.appendLine("[TunCore] Initialisation partition matérielle WHPX (0% QEMU)...")

	// 1. Créer la partition WHPX
	var partition uintptr
	r1, _, _ := procWHvCreatePartition.Call(uintptr(unsafe.Pointer(&partition)))
	if err := hrErr("WHvCreatePartition", r1); err != nil {
		l.failRun(err.Error())
		return
	}
	l.partition = partition
	defer func() {
		l.partition = 0
		procWHvDeletePartition.Call(partition)
	}()

	// 2. Définir 1 vCPU
	var procCount uint32 = 1
	r1, _, _ = procWHvSetPartitionProperty.Call(
		partition,
		uintptr(whvPropProcessorCount),
		uintptr(unsafe.Pointer(&procCount)),
		uintptr(unsafe.Sizeof(procCount)),
	)
	if err := hrErr("WHvSetPartitionProperty(ProcessorCount)", r1); err != nil {
		l.failRun(err.Error())
		return
	}

	// 3. Activer l'émulation matérielle Local APIC (xAPIC) de WHPX (timer Linux intégré)
	var lapicMode uint32 = whvLocalApicModeXApic
	r1, _, _ = procWHvSetPartitionProperty.Call(
		partition,
		uintptr(whvPropLocalApicEmulationMode),
		uintptr(unsafe.Pointer(&lapicMode)),
		uintptr(unsafe.Sizeof(lapicMode)),
	)
	if err := hrErr("WHvSetPartitionProperty(LocalApicEmulationMode)", r1); err != nil {
		l.appendLine("[TunCore INFO] xAPIC WHPX non activé (" + err.Error() + "), poursuite en mode standard.")
	} else {
		l.appendLine("[TunCore] Local APIC matériel (xAPIC) activé sur WHPX.")
	}

	// 4. Finaliser la partition
	r1, _, _ = procWHvSetupPartition.Call(partition)
	if err := hrErr("WHvSetupPartition", r1); err != nil {
		l.failRun(err.Error())
		return
	}

	// 5. Allouer la RAM physique invitée (ex: 256 Mo)
	memSize := uint64(l.cfg.MemoryMB) * 1024 * 1024
	memAddr, _, allocErr := procVirtualAlloc.Call(0, uintptr(memSize), memCommitReserve, pageReadWrite)
	if memAddr == 0 {
		l.failRun(fmt.Sprintf("VirtualAlloc(%d Mo) échoué: %v", l.cfg.MemoryMB, allocErr))
		return
	}
	defer procVirtualFree.Call(memAddr, 0, memRelease)

	guestMem := unsafe.Slice((*byte)(unsafe.Pointer(memAddr)), memSize)

	// 6. Charger le noyau bzImage (Linux 32-bit/64-bit Boot Protocol)
	setupSects := int(bzImage[0x1F1])
	if setupSects == 0 {
		setupSects = 4
	}
	setupSize := (setupSects + 1) * 512
	if setupSize >= len(bzImage) {
		l.failRun("bzImage tronqué (setup_sects invalide)")
		return
	}
	kernelPayload := bzImage[setupSize:]
	if uint64(guestKernelAddr+len(kernelPayload)) >= memSize {
		l.failRun("RAM insuffisante pour charger le noyau Linux")
		return
	}
	copy(guestMem[guestKernelAddr:], kernelPayload)

	// 7. Charger initramfs dans la partie haute sûre de la RAM (aligné 4 Mo)
	var initrdAddr uint32
	var initrdSize uint32
	if len(initrd) > 0 {
		// Placer initrd vers le haut de la RAM (avec marge de 16 Mo en dessous de memSize)
		// ou juste après le noyau si RAM serrée
		maxInitrdEnd := memSize - (16 * 1024 * 1024)
		alignedStart := (maxInitrdEnd - uint64(len(initrd))) & ^uint64(0xFFF)
		minStart := uint64(guestKernelAddr + len(kernelPayload) + 16*1024*1024)
		if alignedStart < minStart {
			l.failRun("RAM insuffisante pour noyau + initramfs (passez à 512 Mo)")
			return
		}
		copy(guestMem[alignedStart:], initrd)
		initrdAddr = uint32(alignedStart)
		initrdSize = uint32(len(initrd))
	}

	// 8. Écrire la ligne de commande noyau à 0x20000
	cmdBytes := append([]byte(l.cfg.Cmdline), 0)
	copy(guestMem[guestCmdlineAddr:], cmdBytes)

	// 9. Construire boot_params ("Zero Page") à 0x7000
	bp := guestMem[guestBootParamsAddr : guestBootParamsAddr+4096]
	// 9a. Déclarer le Framebuffer Linéaire 800x600x32bpp (0xE0000000) dans boot_params.screen_info
	bp[0x0F] = 0x23 // orig_video_isVGA = VIDEO_TYPE_VLFB (VESA Linear Framebuffer)
	binary.LittleEndian.PutUint16(bp[0x12:0x14], FramebufferWidth)
	binary.LittleEndian.PutUint16(bp[0x14:0x16], FramebufferHeight)
	binary.LittleEndian.PutUint16(bp[0x16:0x18], FramebufferBPP)
	binary.LittleEndian.PutUint32(bp[0x18:0x1C], FramebufferGPA)
	binary.LittleEndian.PutUint32(bp[0x1C:0x20], FramebufferAlloc>>16) // en blocs de 64 Ko
	binary.LittleEndian.PutUint16(bp[0x24:0x26], FramebufferPitch)
	bp[0x26] = 8  // red_size
	bp[0x27] = 16 // red_pos
	bp[0x28] = 8  // green_size
	bp[0x29] = 8  // green_pos
	bp[0x2A] = 8  // blue_size
	bp[0x2B] = 0  // blue_pos
	bp[0x2C] = 8  // rsvd_size
	bp[0x2D] = 24 // rsvd_pos

	hdrEnd := 0x202 + int(bzImage[0x201])
	if hdrEnd > 0x290 || hdrEnd > len(bzImage) {
		hdrEnd = 0x290
	}
	copy(bp[0x1F1:hdrEnd], bzImage[0x1F1:hdrEnd])

	bp[0x210] = 0xFF                      // type_of_loader = custom
	bp[0x211] = (bp[0x211] & 0x01) | 0x81 // LOADED_HIGH | CAN_USE_HEAP
	binary.LittleEndian.PutUint16(bp[0x224:0x226], 0xFE00)
	binary.LittleEndian.PutUint32(bp[0x228:0x22C], guestCmdlineAddr)
	binary.LittleEndian.PutUint32(bp[0x218:0x21C], initrdAddr)
	binary.LittleEndian.PutUint32(bp[0x21C:0x220], initrdSize)

	// Carte mémoire E820 (3 entrées)
	bp[0x1E8] = 3
	writeE820Entry(bp, 0, 0x00000000, 0x0009FC00, 1)         // Low RAM
	writeE820Entry(bp, 1, 0x0009FC00, 0x00060400, 2)         // Reserved (EBDA/BIOS)
	writeE820Entry(bp, 2, 0x00100000, memSize-0x00100000, 1) // Main RAM

	// 10. Construire une GDT plate 32-bit/64-bit à 0x500
	gdtEntries := []uint64{
		0x0000000000000000, // 0x00: Null
		0x0000000000000000, // 0x08: Reserved
		0x00CF9B000000FFFF, // 0x10: 32-bit flat code
		0x00CF93000000FFFF, // 0x18: 32-bit flat data
		0x00AF9B000000FFFF, // 0x20: 64-bit flat code
		0x00CF93000000FFFF, // 0x28: 64-bit flat data
	}
	for i, entry := range gdtEntries {
		off := guestGDTAddr + i*8
		binary.LittleEndian.PutUint64(guestMem[off:off+8], entry)
	}

	// 11. Mapper la RAM dans la partition WHPX
	r1, _, _ = procWHvMapGpaRange.Call(partition, memAddr, 0, uintptr(memSize), whvMapRWX)
	if err := hrErr("WHvMapGpaRange", r1); err != nil {
		l.failRun(err.Error())
		return
	}
	defer procWHvUnmapGpaRange.Call(partition, 0, uintptr(memSize))

	// 12. Créer le vCPU #0
	r1, _, _ = procWHvCreateVirtualProcessor.Call(partition, 0, 0)
	if err := hrErr("WHvCreateVirtualProcessor", r1); err != nil {
		l.failRun(err.Error())
		return
	}
	defer procWHvDeleteVirtualProcessor.Call(partition, 0)

	// 13. Configurer le vCPU en mode protégé 32-bit plat (Linux startup_32 -> auto-switch 64-bit)
	regNames := []uint32{
		whvRegCr0, whvRegCr3, whvRegCr4, whvRegEfer,
		whvRegGdtr, whvRegIdtr, whvRegTr,
		whvRegCs, whvRegDs, whvRegEs, whvRegFs, whvRegGs, whvRegSs,
		whvRegRip, whvRegRsp, whvRegRsi, whvRegRdi, whvRegRbp, whvRegRbx,
		whvRegRax, whvRegRcx, whvRegRdx, whvRegRflags,
	}
	regVals := []whvRegValue{
		setReg64(0x00000031), // CR0: PE | ET | NE (32-bit protected mode)
		setReg64(0),          // CR3
		setReg64(0),          // CR4
		setReg64(0),          // EFER
		setTableReg(guestGDTAddr, uint16(len(gdtEntries)*8-1)),
		setTableReg(0, 0),
		setSegmentReg(0, 0xFFFF, 0, 0x008B), // 32-bit busy TSS (requis par Intel VT-x)
		setSegmentReg(0, 0xFFFFFFFF, 0x10, 0xC09B),
		setSegmentReg(0, 0xFFFFFFFF, 0x18, 0xC093),
		setSegmentReg(0, 0xFFFFFFFF, 0x18, 0xC093),
		setSegmentReg(0, 0xFFFFFFFF, 0x18, 0xC093),
		setSegmentReg(0, 0xFFFFFFFF, 0x18, 0xC093),
		setSegmentReg(0, 0xFFFFFFFF, 0x18, 0xC093),
		setReg64(guestKernelAddr),     // RIP = 0x100000 (startup_32)
		setReg64(guestStackAddr),      // RSP
		setReg64(guestBootParamsAddr), // RSI = boot_params
		setReg64(0), setReg64(0), setReg64(0),
		setReg64(0), setReg64(0), setReg64(0),
		setReg64(0x00000002), // RFLAGS (IF=0)
	}
	r1, _, _ = procWHvSetVirtualProcessorRegs.Call(
		partition, 0,
		uintptr(unsafe.Pointer(&regNames[0])),
		uintptr(len(regNames)),
		uintptr(unsafe.Pointer(&regVals[0])),
	)
	if err := hrErr("WHvSetVirtualProcessorRegisters", r1); err != nil {
		l.failRun(err.Error())
		return
	}

	// 13b. Allouer et mapper le Framebuffer linéaire 800x600x32bpp à GPA 0xE0000000 (0% QEMU)
	fbAddr, _, _ := procVirtualAlloc.Call(0, FramebufferAlloc, memCommitReserve, pageReadWrite)
	if fbAddr != 0 {
		defer procVirtualFree.Call(fbAddr, 0, memRelease)
		fbSlice := unsafe.Slice((*byte)(unsafe.Pointer(fbAddr)), FramebufferAlloc)
		if r1, _, _ := procWHvMapGpaRange.Call(partition, fbAddr, FramebufferGPA, FramebufferAlloc, whvMapRWX); int32(r1) >= 0 {
			defer procWHvUnmapGpaRange.Call(partition, FramebufferGPA, FramebufferAlloc)
			l.fb = NewFramebufferDevice(fbSlice)
		}
	}

	// 13c. Attacher le disque persistant VirtIO-Blk s'il existe
	if diskInfo := GetNativeDiskInfo(); diskInfo.Exists {
		if vblk, verr := OpenVirtioBlk(diskInfo.Path, func() { l.requestIRQ(0x25) }); verr == nil && vblk != nil {
			l.vblk = vblk
			defer vblk.Close()
			l.appendLine(fmt.Sprintf("[TunCore] Disque VirtIO-Blk attaché : %s (%d Mo, MMIO=0x%X)", diskInfo.Path, diskInfo.SizeMB, VirtioBlkMMIOBase))
		}
	}

	l.appendLine(fmt.Sprintf(
		"[TunCore] Noyau chargé (%d Ko) + Initramfs (%d Ko) | RAM=%d Mo | FB=800x600x32 | i8042=ON | Boot 100%% natif WHPX...\n",
		len(kernelPayload)/1024, len(initrd)/1024, l.cfg.MemoryMB,
	))

	// 13d. Horloge périodique : n'injecter IRQ0 qu'après programmation réelle du PIT.
	go func() {
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-l.doneCh:
				return
			case <-ticker.C:
				if l.stopping.Load() {
					return
				}
				if l.pit.ConsumeChannel0Tick() {
					l.pic.RaiseIRQ(0)
					if vector, ok := l.pic.NextVector(); ok {
						l.requestIRQ(uint32(vector))
					}
				}
			}
		}
	}()

	// 14. Boucle principale VM-Exit (COM1 UART 8250, PIT 8254, CMOS, PCI stub, Reset/Halt)
	var exitCtx [256]byte
	for !l.stopping.Load() {
		r1, _, _ = procWHvRunVirtualProcessor.Call(
			partition, 0,
			uintptr(unsafe.Pointer(&exitCtx[0])),
			uintptr(len(exitCtx)),
		)
		if err := hrErr("WHvRunVirtualProcessor", r1); err != nil {
			l.failRun(err.Error())
			return
		}
		l.exits.Add(1)

		reason := binary.LittleEndian.Uint32(exitCtx[0:4])
		instLen := uint64(exitCtx[10] & 0x0F)
		vpRip := binary.LittleEndian.Uint64(exitCtx[32:40])

		switch reason {
		case whvExitCanceled:
			if l.stopping.Load() {
				l.appendLine("\n[TunCore] VM Linux arrêtée proprement.")
				return
			}

		case whvExitX64Halt:
			l.appendLine("\n[TunCore] vCPU arrêté (HLT / poweroff).")
			return

		case whvExitX64IoPortAccess:
			accessInfo := binary.LittleEndian.Uint32(exitCtx[68:72])
			portNum := binary.LittleEndian.Uint16(exitCtx[72:74])
			isWrite := (accessInfo & 0x01) != 0
			accessSize := (accessInfo >> 1) & 0x07
			raxVal := binary.LittleEndian.Uint64(exitCtx[80:88])

			if instLen == 0 {
				instLen = 1
			}

			if isWrite {
				bVal := byte(raxVal & 0xFF)
				switch {
				case portNum >= 0x3F8 && portNum <= 0x3FF:
					l.uart.WritePort(portNum-0x3F8, bVal)
				case portNum == 0xE9:
					l.appendOutput(bVal)
				case portNum == 0x61:
					l.pit.WritePort61(bVal)
				case portNum == 0x43:
					l.pit.WriteCommand(bVal)
				case portNum == 0x40:
					l.pit.WriteChannel0(bVal)
				case portNum == 0x42:
					l.pit.WriteChannel2(bVal)
				case portNum == 0x70:
					l.rtc.Select(bVal)
				case portNum == 0x71:
					l.rtc.Write(bVal)
				case portNum == 0x20 || portNum == 0x21 || portNum == 0xA0 || portNum == 0xA1:
					l.pic.WritePort(portNum, bVal)
				case portNum == 0x64 && bVal == 0xFE:
					l.appendLine("\n[TunCore] Reset / arrêt demandé par Linux (port 0x64).")
					return
				case portNum == 0x64:
					l.i8042.WriteCommand(bVal)
				case portNum == 0x60:
					l.i8042.WriteData(bVal)
				case portNum == 0xCF9 && (bVal&0x04) != 0:
					l.appendLine("\n[TunCore] Reset / arrêt demandé par Linux (port 0xCF9).")
					return
				}

				nextNames := []uint32{whvRegRip}
				nextVals := []whvRegValue{setReg64(vpRip + instLen)}
				procWHvSetVirtualProcessorRegs.Call(
					partition, 0,
					uintptr(unsafe.Pointer(&nextNames[0])), 1,
					uintptr(unsafe.Pointer(&nextVals[0])),
				)
			} else {
				var inVal uint32 = 0xFFFFFFFF
				switch {
				case portNum >= 0x3F8 && portNum <= 0x3FF:
					inVal = uint32(l.uart.ReadPort(portNum - 0x3F8))
				case portNum == 0x61:
					inVal = uint32(l.pit.ReadPort61())
				case portNum == 0x40:
					inVal = uint32(l.pit.ReadChannel0())
				case portNum == 0x42:
					inVal = uint32(l.pit.ReadChannel2())
				case portNum == 0x70:
					inVal = 0
				case portNum == 0x71:
					inVal = uint32(l.rtc.Read())
				case portNum == 0x64:
					inVal = uint32(l.i8042.ReadStatus())
				case portNum == 0x60:
					inVal = uint32(l.i8042.ReadData())
				case portNum == 0x20 || portNum == 0x21 || portNum == 0xA0 || portNum == 0xA1:
					inVal = uint32(l.pic.ReadPort(portNum))
				case portNum == 0x80:
					inVal = 0x00
				}

				var newRax uint64
				switch accessSize {
				case 1:
					newRax = (raxVal & ^uint64(0xFF)) | uint64(inVal&0xFF)
				case 2:
					newRax = (raxVal & ^uint64(0xFFFF)) | uint64(inVal&0xFFFF)
				default:
					newRax = uint64(inVal)
				}
				nextNames := []uint32{whvRegRax, whvRegRip}
				nextVals := []whvRegValue{setReg64(newRax), setReg64(vpRip + instLen)}
				procWHvSetVirtualProcessorRegs.Call(
					partition, 0,
					uintptr(unsafe.Pointer(&nextNames[0])), 2,
					uintptr(unsafe.Pointer(&nextVals[0])),
				)
			}

		case whvExitX64MsrAccess:
			msrInfo := binary.LittleEndian.Uint32(exitCtx[48:52])
			isWrite := (msrInfo & 0x01) != 0
			if instLen == 0 {
				instLen = 2
			}
			if isWrite {
				nextNames := []uint32{whvRegRip}
				nextVals := []whvRegValue{setReg64(vpRip + instLen)}
				procWHvSetVirtualProcessorRegs.Call(
					partition, 0,
					uintptr(unsafe.Pointer(&nextNames[0])), 1,
					uintptr(unsafe.Pointer(&nextVals[0])),
				)
			} else {
				nextNames := []uint32{whvRegRax, whvRegRdx, whvRegRip}
				nextVals := []whvRegValue{setReg64(0), setReg64(0), setReg64(vpRip + instLen)}
				procWHvSetVirtualProcessorRegs.Call(
					partition, 0,
					uintptr(unsafe.Pointer(&nextNames[0])), 3,
					uintptr(unsafe.Pointer(&nextVals[0])),
				)
			}

		case whvExitMemoryAccess:
			// WHV_MEMORY_ACCESS_CONTEXT begins at offset 48 in the exit
			// union. Its instruction bytes occupy 0..19, AccessInfo is at
			// +20, GPA at +24, and GVA at +32. Reading +8 here would read
			// captured instruction bytes and produce bogus GPAs such as
			// 0x77850F747269763D instead of the VirtIO-MMIO address.
			accessInfo := binary.LittleEndian.Uint32(exitCtx[68:72])
			isWrite := (accessInfo & 0x03) == 1
			gpa := binary.LittleEndian.Uint64(exitCtx[72:80])
			if l.vblk != nil && gpa >= VirtioBlkMMIOBase && gpa < VirtioBlkMMIOBase+VirtioBlkMMIOSize {
				off := gpa - VirtioBlkMMIOBase
				if isWrite {
					// Lire RAX comme valeur d'écriture MMIO 32-bit standard
					rNames := []uint32{whvRegRax}
					var rVals [1]whvRegValue
					procWHvGetVirtualProcessorRegs.Call(partition, 0, uintptr(unsafe.Pointer(&rNames[0])), 1, uintptr(unsafe.Pointer(&rVals[0])))
					val := binary.LittleEndian.Uint32(rVals[0][0:4])
					l.vblk.WriteMMIO(off, val, guestMem)
					if instLen == 0 {
						instLen = 2
					}
					nextNames := []uint32{whvRegRip}
					nextVals := []whvRegValue{setReg64(vpRip + instLen)}
					procWHvSetVirtualProcessorRegs.Call(partition, 0, uintptr(unsafe.Pointer(&nextNames[0])), 1, uintptr(unsafe.Pointer(&nextVals[0])))
				} else {
					val := l.vblk.ReadMMIO(off)
					if instLen == 0 {
						instLen = 2
					}
					nextNames := []uint32{whvRegRax, whvRegRip}
					nextVals := []whvRegValue{setReg64(uint64(val)), setReg64(vpRip + instLen)}
					procWHvSetVirtualProcessorRegs.Call(partition, 0, uintptr(unsafe.Pointer(&nextNames[0])), 2, uintptr(unsafe.Pointer(&nextVals[0])))
				}
			} else if instLen > 0 {
				nextNames := []uint32{whvRegRip}
				nextVals := []whvRegValue{setReg64(vpRip + instLen)}
				procWHvSetVirtualProcessorRegs.Call(
					partition, 0,
					uintptr(unsafe.Pointer(&nextNames[0])), 1,
					uintptr(unsafe.Pointer(&nextVals[0])),
				)
			} else {
				l.failRun(fmt.Sprintf("accès mémoire MMIO non géré (GPA=0x%X, RIP=0x%X)", gpa, vpRip))
				return
			}

		case whvExitUnrecoverable:
			l.appendLine(fmt.Sprintf("\n[TunCore] Triple fault / Reset CPU à RIP=0x%X (fin de session).", vpRip))
			return

		case whvExitInvalidVpReg:
			l.failRun(fmt.Sprintf("WHvRunVpExitReasonInvalidVpRegisterValue à RIP=0x%X", vpRip))
			return

		default:
			l.failRun(fmt.Sprintf("sortie vCPU inattendue (0x%X) à RIP=0x%X", reason, vpRip))
			return
		}
	}
}
