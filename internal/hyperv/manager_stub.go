//go:build !windows

// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package hyperv

import "fmt"

func CheckCapability() Capability {
	return Capability{
		Available: false,
		Message:   "Hyper-V Natif disponible sur Windows 10/11 uniquement. Utilisez QEMU (KVM/HVF) sur cet OS.",
	}
}
func InvalidateCache()       {}
func Exists(ism string) bool { return false }
func LoadConfig(ism string) (Config, error) {
	return Config{}, fmt.Errorf("Hyper-V non disponible hors Windows")
}
func CreateVM(cfg Config) (Config, error) {
	return cfg, fmt.Errorf("Hyper-V non disponible hors Windows")
}
func OpenConsole(ism string) error        { return fmt.Errorf("non disponible") }
func StartVM(ism string) error            { return fmt.Errorf("non disponible") }
func StopVM(ism string, force bool) error { return fmt.Errorf("non disponible") }
func PauseVM(ism string) error            { return fmt.Errorf("non disponible") }
func ResumeVM(ism string) error           { return fmt.Errorf("non disponible") }
func RebootVM(ism string) error           { return fmt.Errorf("non disponible") }
func EjectISO(ism string) (Config, error) { return Config{}, fmt.Errorf("non disponible") }
func UpdateVM(ism string, mokh, dhakraMB int, iso, reseau, switchName, physAdapter string, vlanID int, macAddr string, macSpoofing bool, resolution, notes string, secureBoot bool) (Config, error) {
	return Config{}, fmt.Errorf("non disponible")
}
func ResizeDisk(ism string, extraGB int) (Config, error) {
	return Config{}, fmt.Errorf("non disponible")
}
func DeleteVM(ism string) error                     { return fmt.Errorf("non disponible") }
func ListSnapshots(ism string) ([]Snapshot, error)  { return nil, fmt.Errorf("non disponible") }
func CreateSnapshot(ism, tag string) error          { return fmt.Errorf("non disponible") }
func RestoreSnapshot(ism, tag string) error         { return fmt.Errorf("non disponible") }
func DeleteSnapshot(ism, tag string) error          { return fmt.Errorf("non disponible") }
func ReadLogs(ism string) (string, error)           { return "", fmt.Errorf("non disponible") }
func GetAllStatus() ([]StatusView, error)           { return []StatusView{}, nil }
func CloneVM(srcIsm, dstIsm string) (Config, error) { return Config{}, fmt.Errorf("non disponible") }
func CompactDisk(ism string) (string, error)        { return "", fmt.Errorf("non disponible") }
func SetNetworkIsolation(ism string, isolated bool) (Config, error) {
	return Config{}, fmt.Errorf("non disponible")
}
func SetNestedVirtualization(ism string, enabled bool) (Config, error) {
	return Config{}, fmt.Errorf("non disponible")
}
func SandboxSnapshot(ism string) error       { return fmt.Errorf("non disponible") }
func ResetSandbox(ism string) error          { return fmt.Errorf("non disponible") }
func EnableEnhancedSession(ism string) error { return fmt.Errorf("non disponible") }

func GetGuestIPs(ism string) ([]string, error) { return []string{}, nil }
