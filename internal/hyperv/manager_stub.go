//go:build !windows

package hyperv

import "fmt"

func CheckCapability() Capability {
	return Capability{
		Available: false,
		Message:   "Hyper-V Natif disponible sur Windows 10/11 uniquement. Utilisez QEMU (KVM/HVF) sur cet OS.",
	}
}
func Exists(ism string) bool                                    { return false }
func CreateVM(cfg Config) (Config, error)                       { return cfg, fmt.Errorf("Hyper-V non disponible hors Windows") }
func OpenConsole(ism string) error                              { return fmt.Errorf("non disponible") }
func StartVM(ism string) error                                  { return fmt.Errorf("non disponible") }
func StopVM(ism string, force bool) error                       { return fmt.Errorf("non disponible") }
func PauseVM(ism string) error                                  { return fmt.Errorf("non disponible") }
func ResumeVM(ism string) error                                 { return fmt.Errorf("non disponible") }
func RebootVM(ism string) error                                 { return fmt.Errorf("non disponible") }
func EjectISO(ism string) (Config, error)                       { return Config{}, fmt.Errorf("non disponible") }
func UpdateVM(ism string, mokh, dhakraMB int, iso, reseau, notes string, secureBoot bool) (Config, error) {
	return Config{}, fmt.Errorf("non disponible")
}
func ResizeDisk(ism string, extraGB int) (Config, error)        { return Config{}, fmt.Errorf("non disponible") }
func DeleteVM(ism string) error                                 { return fmt.Errorf("non disponible") }
func ListSnapshots(ism string) ([]Snapshot, error)              { return nil, fmt.Errorf("non disponible") }
func CreateSnapshot(ism, tag string) error                      { return fmt.Errorf("non disponible") }
func RestoreSnapshot(ism, tag string) error                     { return fmt.Errorf("non disponible") }
func DeleteSnapshot(ism, tag string) error                      { return fmt.Errorf("non disponible") }
func ReadLogs(ism string) (string, error)                       { return "", fmt.Errorf("non disponible") }
func GetAllStatus() ([]StatusView, error)                       { return []StatusView{}, nil }
