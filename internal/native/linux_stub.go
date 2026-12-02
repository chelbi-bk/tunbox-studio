//go:build !windows

// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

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

func getActiveFramebuffer() *FramebufferDevice { return nil }
func SendLinuxScancodes(codes []byte) error    { return fmt.Errorf("WHPX disponible uniquement sur Windows") }
func SendLinuxMouse(buttons byte, dx, dy int8) error { return fmt.Errorf("WHPX disponible uniquement sur Windows") }
