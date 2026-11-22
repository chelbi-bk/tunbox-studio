//go:build !windows

package native

import "runtime"

// CheckCapability indique que le pilote WHPX direct est réservé à Windows.
func CheckCapability() Capability {
	return Capability{
		Supported:         false,
		Engine:            "TunCore Native (" + runtime.GOOS + ")",
		HypervisorPresent: false,
		Message:           "El moteur natif WinHvPlatform.dll yekhdem 3la Windows 10/11. 3la Linux/macOS asta3mel KVM/HVF.",
		EnableHint:        "Sur Linux, vérifiez /dev/kvm ; sur macOS, Hypervisor.framework est utilisé automatiquement.",
	}
}

// RunNativeGuest renvoie une erreur explicite hors Windows.
func RunNativeGuest(iterations uint32, binPath string) RunResult {
	return RunResult{
		Success: false,
		Engine:  "TunCore Native (" + runtime.GOOS + ")",
		Error:   "Moteur natif WinHvPlatform.dll disponible sur Windows 10/11 uniquement.",
	}
}
