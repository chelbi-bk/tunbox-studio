// Copyright (C) 2026 chelbi-bk (TunBox Studio 5.0 Kerkennah)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial

package native

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const (
	VirtioBlkMMIOBase = 0xD0000000
	VirtioBlkMMIOSize = 0x1000
	VirtioMagic       = 0x74726976 // "virt"
	VirtioVersion     = 2
	VirtioDeviceBlk   = 2
	VirtioVendorID    = 0x54554E42 // "TUNB"
)

// NativeDiskInfo décrit le disque virtuel persistant VirtIO-Blk de TunCore Silicon.
type NativeDiskInfo struct {
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	SizeMB   int64  `json:"size_mb"`
	Sectors  uint64 `json:"sectors"`
	MMIOBase string `json:"mmio_base"`
}

func DefaultNativeDiskPath() string {
	return filepath.Join(NativeLinuxDir(), "kerkennah-disk.img")
}

// GetNativeDiskInfo retourne l'état du disque virtuel persistant TunCore.
func GetNativeDiskInfo() NativeDiskInfo {
	p := DefaultNativeDiskPath()
	info := NativeDiskInfo{
		Path:     p,
		MMIOBase: fmt.Sprintf("0x%X", VirtioBlkMMIOBase),
	}
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		info.Exists = true
		info.SizeMB = st.Size() / (1024 * 1024)
		info.Sectors = uint64(st.Size() / 512)
	}
	return info
}

// CreateOrResizeNativeDisk crée ou agrandit un disque brut sparse persistant (64 Mo à 64 Go) en Go pur.
func CreateOrResizeNativeDisk(sizeMB int64) (NativeDiskInfo, error) {
	if sizeMB < 64 || sizeMB > 65536 {
		return GetNativeDiskInfo(), fmt.Errorf("taille disque invalide (64 Mo à 65536 Mo)")
	}
	dir := NativeLinuxDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return GetNativeDiskInfo(), err
	}
	p := DefaultNativeDiskPath()
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return GetNativeDiskInfo(), err
	}
	defer f.Close()
	if err := f.Truncate(sizeMB * 1024 * 1024); err != nil {
		return GetNativeDiskInfo(), err
	}
	return GetNativeDiskInfo(), nil
}

// VirtioBlkDevice implémente un périphérique bloc VirtIO MMIO v2 complet avec virtqueue.
type VirtioBlkDevice struct {
	mu           sync.Mutex
	file         *os.File
	sectors      uint64
	status       uint32
	devFeatSel   uint32
	drvFeatSel   uint32
	drvFeatures  uint64
	qSel         uint32
	qNum         uint32
	qReady       uint32
	qDescAddr    uint64
	qAvailAddr   uint64
	qUsedAddr    uint64
	lastAvailIdx uint16
	isrStatus    uint32
	onInterrupt  func()
}

func OpenVirtioBlk(path string, onIRQ func()) (*VirtioBlkDevice, error) {
	if path == "" {
		return nil, nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	return &VirtioBlkDevice{
		file:        f,
		sectors:     uint64(st.Size() / 512),
		onInterrupt: onIRQ,
	}, nil
}

func (v *VirtioBlkDevice) Close() {
	if v == nil {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.file != nil {
		_ = v.file.Close()
		v.file = nil
	}
}

func (v *VirtioBlkDevice) ReadMMIO(offset uint64) uint32 {
	v.mu.Lock()
	defer v.mu.Unlock()
	switch offset {
	case 0x000:
		return VirtioMagic
	case 0x004:
		return VirtioVersion
	case 0x008:
		return VirtioDeviceBlk
	case 0x00C:
		return VirtioVendorID
	case 0x010: // DeviceFeatures
		if v.devFeatSel == 1 {
			return 1 // VIRTIO_F_VERSION_1 (bit 32)
		}
		return 0
	case 0x034: // QueueNumMax
		if v.qSel == 0 {
			return 128
		}
		return 0
	case 0x044: // QueueReady
		return v.qReady
	case 0x060: // InterruptStatus
		return v.isrStatus
	case 0x070: // Status
		return v.status
	case 0x0FC: // ConfigGeneration
		return 0
	case 0x100: // Config space: capacity low 32 bits
		return uint32(v.sectors & 0xFFFFFFFF)
	case 0x104: // Config space: capacity high 32 bits
		return uint32(v.sectors >> 32)
	default:
		return 0
	}
}

func (v *VirtioBlkDevice) WriteMMIO(offset uint64, val uint32, guestMem []byte) {
	v.mu.Lock()
	triggerIRQ := false
	switch offset {
	case 0x014:
		v.devFeatSel = val
	case 0x020:
		if v.drvFeatSel == 0 {
			v.drvFeatures = (v.drvFeatures & 0xFFFFFFFF00000000) | uint64(val)
		} else {
			v.drvFeatures = (v.drvFeatures & 0x00000000FFFFFFFF) | (uint64(val) << 32)
		}
	case 0x024:
		v.drvFeatSel = val
	case 0x030:
		v.qSel = val
	case 0x038:
		v.qNum = val
	case 0x044:
		v.qReady = val
	case 0x050: // QueueNotify
		if v.qReady != 0 && v.qNum > 0 && len(guestMem) > 0 {
			if v.processQueueLocked(guestMem) {
				v.isrStatus |= 1
				triggerIRQ = true
			}
		}
	case 0x064: // InterruptACK
		v.isrStatus &^= val
	case 0x070: // Status
		v.status = val
		if val == 0 {
			v.qReady = 0
			v.lastAvailIdx = 0
			v.isrStatus = 0
		}
	case 0x080:
		v.qDescAddr = (v.qDescAddr & 0xFFFFFFFF00000000) | uint64(val)
	case 0x084:
		v.qDescAddr = (v.qDescAddr & 0x00000000FFFFFFFF) | (uint64(val) << 32)
	case 0x090:
		v.qAvailAddr = (v.qAvailAddr & 0xFFFFFFFF00000000) | uint64(val)
	case 0x094:
		v.qAvailAddr = (v.qAvailAddr & 0x00000000FFFFFFFF) | (uint64(val) << 32)
	case 0x0A0:
		v.qUsedAddr = (v.qUsedAddr & 0xFFFFFFFF00000000) | uint64(val)
	case 0x0A4:
		v.qUsedAddr = (v.qUsedAddr & 0x00000000FFFFFFFF) | (uint64(val) << 32)
	}
	cb := v.onInterrupt
	v.mu.Unlock()

	if triggerIRQ && cb != nil {
		cb()
	}
}

func (v *VirtioBlkDevice) processQueueLocked(mem []byte) bool {
	if v.file == nil || v.qNum == 0 || v.qNum > 128 ||
		v.qAvailAddr > uint64(len(mem))-4 || v.qUsedAddr > uint64(len(mem))-4 {
		return false
	}
	availIdx := binary.LittleEndian.Uint16(mem[v.qAvailAddr+2 : v.qAvailAddr+4])
	processed := false

	for v.lastAvailIdx != availIdx {
		ringSlot := uint64(v.lastAvailIdx % uint16(v.qNum))
		headOff := v.qAvailAddr + 4 + ringSlot*2
		if headOff > uint64(len(mem))-2 {
			break
		}
		head := binary.LittleEndian.Uint16(mem[headOff : headOff+2])
		written := v.handleChainLocked(mem, head)

		usedIdx := binary.LittleEndian.Uint16(mem[v.qUsedAddr+2 : v.qUsedAddr+4])
		usedSlot := uint64(usedIdx % uint16(v.qNum))
		uOff := v.qUsedAddr + 4 + usedSlot*8
		if uOff+8 <= uint64(len(mem)) {
			binary.LittleEndian.PutUint32(mem[uOff:uOff+4], uint32(head))
			binary.LittleEndian.PutUint32(mem[uOff+4:uOff+8], written)
			binary.LittleEndian.PutUint16(mem[v.qUsedAddr+2:v.qUsedAddr+4], usedIdx+1)
		}
		v.lastAvailIdx++
		processed = true
	}
	return processed
}

func (v *VirtioBlkDevice) handleChainLocked(mem []byte, head uint16) uint32 {
	if v.qNum == 0 || uint32(head) >= v.qNum {
		return 0
	}
	// Descripteur 0 : en-tête requête VirtIO-Blk (16 octets : type uint32, reserved uint32, sector uint64)
	readDesc := func(idx uint16) (addr uint64, length uint32, flags uint16, next uint16, ok bool) {
		off := v.qDescAddr + uint64(idx)*16
		if off < v.qDescAddr || off > uint64(len(mem))-16 {
			return 0, 0, 0, 0, false
		}
		return binary.LittleEndian.Uint64(mem[off : off+8]),
			binary.LittleEndian.Uint32(mem[off+8 : off+12]),
			binary.LittleEndian.Uint16(mem[off+12 : off+14]),
			binary.LittleEndian.Uint16(mem[off+14 : off+16]),
			true
	}

	hAddr, hLen, hFlags, nextIdx, ok := readDesc(head)
	if !ok || hLen < 16 || hAddr > uint64(len(mem))-16 {
		return 0
	}
	reqType := binary.LittleEndian.Uint32(mem[hAddr : hAddr+4])
	sector := binary.LittleEndian.Uint64(mem[hAddr+8 : hAddr+16])
	if reqType != 0 && reqType != 1 {
		return 0
	}
	if sector >= v.sectors || sector > uint64(^uint64(0)/512) {
		return 0
	}
	fileOff := int64(sector * 512)
	capacityBytes := v.sectors * 512

	var totalWritten uint32
	statusByte := byte(0) // VIRTIO_BLK_S_OK
	visited := make([]bool, v.qNum)

	cur := nextIdx
	hasNext := (hFlags & 1) != 0
	for hasNext {
		if uint32(cur) >= v.qNum || visited[cur] {
			statusByte = 1
			break
		}
		visited[cur] = true
		dAddr, dLen, dFlags, dNext, dok := readDesc(cur)
		if !dok || dAddr > uint64(len(mem)) || uint64(dLen) > uint64(len(mem))-dAddr {
			statusByte = 1
			break
		}
		isLast := (dFlags & 1) == 0
		if isLast && dLen == 1 {
			mem[dAddr] = statusByte
			totalWritten += 1
			break
		}
		buf := mem[dAddr : dAddr+uint64(dLen)]
		if uint64(dLen) > capacityBytes-uint64(fileOff) {
			statusByte = 1
			break
		}
		switch reqType {
		case 0: // VIRTIO_BLK_T_IN (lecture disque -> RAM invité)
			n, err := v.file.ReadAt(buf, fileOff)
			if err != nil && n == 0 {
				statusByte = 1
			}
			fileOff += int64(dLen)
			totalWritten += dLen
		case 1: // VIRTIO_BLK_T_OUT (écriture RAM invité -> disque)
			if _, err := v.file.WriteAt(buf, fileOff); err != nil {
				statusByte = 1
			}
			fileOff += int64(dLen)
		}
		cur = dNext
		hasNext = !isLast
	}
	return totalWritten
}
