//go:build !windows

package native

import "fmt"

func StartLinuxVM(cfg LinuxBootConfig) error {
	return fmt.Errorf("TunCore Native Linux (WinHvPlatform.dll) est disponible sous Windows 10/11 uniquement")
}

func StopLinuxVM() error {
	return fmt.Errorf("non disponible sur cet OS")
}

func SendLinuxInput(text string) error {
	return fmt.Errorf("non disponible sur cet OS")
}

func GetLinuxStatus() LinuxStatus {
	return LinuxStatus{Engine: "TunCore Native Linux (stub)"}
}
