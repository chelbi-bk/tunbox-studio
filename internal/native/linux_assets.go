// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package native

import (
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"tunbox/internal/portable"
)

const (
	AlpineKernelURL     = "https://dl-cdn.alpinelinux.org/alpine/latest-stable/releases/x86_64/netboot/vmlinuz-virt"
	AlpineInitramfsURL  = "https://dl-cdn.alpinelinux.org/alpine/latest-stable/releases/x86_64/netboot/initramfs-virt"
	DefaultLinuxCmdline = "console=ttyS0,115200n8 earlycon=uart8250,io,0x3f8,115200n8 nokaslr acpi=off reboot=k panic=1 clocksource=jiffies lpj=10000000 virtio_mmio.device=0x1000@0xD0000000:5 rdinit=/tunbox-init"
)

// LinuxAssets décrit la présence locale du noyau et de l'initramfs pour TunCore Linux.
type LinuxAssets struct {
	Dir             string  `json:"dir"`
	KernelPath      string  `json:"kernel_path"`
	InitramfsPath   string  `json:"initramfs_path"`
	KernelReady     bool    `json:"kernel_ready"`
	InitramfsReady  bool    `json:"initramfs_ready"`
	KernelSizeMB    float64 `json:"kernel_size_mb"`
	InitramfsSizeMB float64 `json:"initramfs_size_mb"`
	DefaultCmdline  string  `json:"default_cmdline"`
}

// LinuxBootConfig contient les paramètres de lancement d'une VM Linux 100% native WHPX.
type LinuxBootConfig struct {
	KernelPath    string `json:"kernel_path"`
	InitramfsPath string `json:"initramfs_path"`
	MemoryMB      int    `json:"memory_mb"`
	Cmdline       string `json:"cmdline"`
	InjectShell   bool   `json:"inject_shell"`
}

// LinuxStatus expose l'état temps réel de la VM Linux native TunCore.
type LinuxStatus struct {
	Running    bool    `json:"running"`
	Engine     string  `json:"engine"`
	KernelPath string  `json:"kernel_path"`
	MemoryMB   int     `json:"memory_mb"`
	ExitCount  uint64  `json:"exit_count"`
	UptimeSec  float64 `json:"uptime_sec"`
	Output     string  `json:"output"`
	LastError  string  `json:"last_error,omitempty"`
}

func NativeLinuxDir() string {
	return portable.SubDir("native-linux")
}

func GetLinuxAssets() LinuxAssets {
	dir := NativeLinuxDir()
	kPath := filepath.Join(dir, "vmlinuz-virt")
	iPath := filepath.Join(dir, "initramfs-virt")
	a := LinuxAssets{
		Dir:            dir,
		KernelPath:     kPath,
		InitramfsPath:  iPath,
		DefaultCmdline: DefaultLinuxCmdline,
	}
	if st, err := os.Stat(kPath); err == nil && st.Size() > 1024*512 {
		a.KernelReady = true
		a.KernelSizeMB = float64(st.Size()) / (1024 * 1024)
	}
	if st, err := os.Stat(iPath); err == nil && st.Size() > 1024*512 {
		a.InitramfsReady = true
		a.InitramfsSizeMB = float64(st.Size()) / (1024 * 1024)
	}
	return a
}

func downloadFile(url, dst string) error {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("erreur téléchargement %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("serveur Alpine a répondu HTTP %d pour %s", resp.StatusCode, url)
	}
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	return os.Rename(tmp, dst)
}

func validKernelAsset(path string) bool {
	data, err := os.ReadFile(path)
	return err == nil && len(data) > 1024*512 && len(data) >= 0x206 && binary.LittleEndian.Uint32(data[0x202:0x206]) == 0x53726448
}

func validInitramfsAsset(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Size() > 1024*512
}

// DownloadAlpineAssets télécharge vmlinuz-virt et initramfs-virt officiels (Alpine x86_64).
func DownloadAlpineAssets() (LinuxAssets, error) {
	dir := NativeLinuxDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return GetLinuxAssets(), err
	}
	kPath := filepath.Join(dir, "vmlinuz-virt")
	iPath := filepath.Join(dir, "initramfs-virt")
	// Keep the operation idempotent. This also avoids trying to replace a valid
	// kernel that the running UI or a diagnostic process currently has open.
	if validKernelAsset(kPath) && validInitramfsAsset(iPath) {
		_ = os.Remove(kPath + ".tmp")
		return GetLinuxAssets(), nil
	}

	if err := downloadFile(AlpineKernelURL, kPath); err != nil {
		return GetLinuxAssets(), err
	}
	// Vérifier signature Linux bzImage ("HdrS" à 0x202)
	data, err := os.ReadFile(kPath)
	if err != nil || len(data) < 0x250 || binary.LittleEndian.Uint32(data[0x202:0x206]) != 0x53726448 {
		_ = os.Remove(kPath)
		return GetLinuxAssets(), fmt.Errorf("el fichier vmlinuz-virt téléchargé mouch bzImage valide")
	}

	if err := downloadFile(AlpineInitramfsURL, iPath); err != nil {
		return GetLinuxAssets(), err
	}
	return GetLinuxAssets(), nil
}
