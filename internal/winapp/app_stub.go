//go:build !windows

// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package winapp

import (
	"fmt"
	"os/exec"
)

func IsAdmin() bool                             { return false }
func RelaunchAsAdmin(args []string) bool        { return false }
func AttachParentConsole()                      {}
func HideCommandWindow(cmd *exec.Cmd)           {}
func ShowErrorDialog(title, msg string)         {}
func OpenFolderInExplorer(dir string) error     { return fmt.Errorf("Windows uniquement") }
func GetClipboardText() (string, error)         { return "", fmt.Errorf("Windows uniquement") }
func SetClipboardText(text string) error        { return fmt.Errorf("Windows uniquement") }
func RunNativeWindow(appURL, title, profileDir string, iconBytes []byte, registerClose func(func())) (bool, error) {
	return false, fmt.Errorf("native Win32 WebView2 window is Windows-specific")
}
func LaunchAppHostFallback(appURL, profileDir string) (*exec.Cmd, error) {
	return nil, fmt.Errorf("apphost fallback is Windows-specific")
}
func PickISOFile() (string, error)               { return "", fmt.Errorf("Windows uniquement") }
func AcquireSingleInstanceMutex() bool                 { return true }

type HostMemoryInfo struct {
	TotalMB     uint64 `json:"total_mb"`
	AvailMB     uint64 `json:"avail_mb"`
	UsedMB      uint64 `json:"used_mb"`
	UsedPercent uint32 `json:"used_percent"`
}

func GetHostMemory() HostMemoryInfo { return HostMemoryInfo{} }
