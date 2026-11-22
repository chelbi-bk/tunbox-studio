//go:build !windows

package winapp

import (
	"fmt"
	"os/exec"
)

func IsAdmin() bool                      { return false }
func RelaunchAsAdmin(args []string) bool { return false }
func AttachParentConsole()               {}
func HideCommandWindow(cmd *exec.Cmd)    {}
func ShowErrorDialog(title, msg string)  {}
func RunNativeWindow(appURL, title, profileDir string, iconBytes []byte, registerClose func(func())) (bool, error) {
	return false, fmt.Errorf("native Win32 WebView2 window is Windows-specific")
}
func LaunchAppHostFallback(appURL, profileDir string) (*exec.Cmd, error) {
	return nil, fmt.Errorf("apphost fallback is Windows-specific")
}
