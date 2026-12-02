//go:build !windows

// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package native

import "runtime"

// CheckCapability indique que le pilote WHPX direct est réservé à Windows.
func CheckCapability() Capability {
	return Capability{
		Supported:         false,
		Engine:            "TunCore Native (" + runtime.GOOS + ")",
		HypervisorPresent: false,
		Message:           "El moteur natif WinHvPlatform.dll ye5dem 3la Windows 10/11. 3la Linux/macOS esta3mel KVM/HVF.",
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
