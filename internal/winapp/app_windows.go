//go:build windows

package winapp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2"
)

var (
	modShell32           = syscall.NewLazyDLL("shell32.dll")
	modUser32            = syscall.NewLazyDLL("user32.dll")
	modKernel32          = syscall.NewLazyDLL("kernel32.dll")
	modDwmapi            = syscall.NewLazyDLL("dwmapi.dll")
	procIsUserAnAdmin    = modShell32.NewProc("IsUserAnAdmin")
	procShellExecuteW    = modShell32.NewProc("ShellExecuteW")
	procMessageBoxW      = modUser32.NewProc("MessageBoxW")
	procLoadImageW       = modUser32.NewProc("LoadImageW")
	procSendMessageW     = modUser32.NewProc("SendMessageW")
	procAttachConsole    = modKernel32.NewProc("AttachConsole")
	procDwmSetWindowAttr = modDwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	attachParentProcess  = ^uintptr(0) // (DWORD)-1
	swShowNormal         = 1
	mbIconError          = 0x00000010
	imageIcon            = 1
	lrLoadFromFile       = 0x00000010
	wmSetIcon            = 0x0080
	iconSmall            = 0
	iconBig              = 1
	dwmwaImmersiveDark20 = 20
	dwmwaImmersiveDark19 = 19
)

// IsAdmin retourne true si le processus courant s'exécute avec les privilèges Administrateur.
func IsAdmin() bool {
	r1, _, _ := procIsUserAnAdmin.Call()
	return r1 != 0
}

func quoteWinArg(a string) string {
	if a == "" {
		return `""`
	}
	if !strings.ContainsAny(a, " \t\"") {
		return a
	}
	return `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
}

// RelaunchAsAdmin relance l'exécutable courant avec élévation UAC ("runas").
// Retourne true si l'instance élevée a bien été lancée (le processus courant doit alors quitter).
func RelaunchAsAdmin(args []string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	cwd, _ := os.Getwd()
	quoted := make([]string, 0, len(args))
	for _, a := range args {
		quoted = append(quoted, quoteWinArg(a))
	}

	verbPtr, _ := syscall.UTF16PtrFromString("runas")
	filePtr, _ := syscall.UTF16PtrFromString(exe)
	paramPtr, _ := syscall.UTF16PtrFromString(strings.Join(quoted, " "))
	dirPtr, _ := syscall.UTF16PtrFromString(cwd)

	r1, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		uintptr(unsafe.Pointer(paramPtr)),
		uintptr(unsafe.Pointer(dirPtr)),
		swShowNormal,
	)
	return r1 > 32
}

// AttachParentConsole rattache stdout/stderr au terminal parent pour les commandes CLI
// lorsque tunbox.exe est compilé en mode GUI (-H=windowsgui).
func AttachParentConsole() {
	r1, _, _ := procAttachConsole.Call(attachParentProcess)
	if r1 == 0 {
		return
	}
	if out, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = out
		os.Stderr = out
	}
	if in, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
		os.Stdin = in
	}
}

// HideCommandWindow empêche l'apparition furtive d'une fenêtre noire lors des appels PowerShell / qemu-img.
func HideCommandWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
}

// ShowErrorDialog affiche une boîte de dialogue Windows native en cas d'erreur critique en mode GUI.
func ShowErrorDialog(title, msg string) {
	tPtr, _ := syscall.UTF16PtrFromString(title)
	mPtr, _ := syscall.UTF16PtrFromString(msg)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), mbIconError)
}

func applyDarkTitlebar(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	var dark int32 = 1
	r1, _, _ := procDwmSetWindowAttr.Call(
		hwnd,
		dwmwaImmersiveDark20,
		uintptr(unsafe.Pointer(&dark)),
		unsafe.Sizeof(dark),
	)
	if r1 != 0 {
		procDwmSetWindowAttr.Call(
			hwnd,
			dwmwaImmersiveDark19,
			uintptr(unsafe.Pointer(&dark)),
			unsafe.Sizeof(dark),
		)
	}
}

func applyWindowIcon(hwnd uintptr, icoPath string) {
	if hwnd == 0 || icoPath == "" {
		return
	}
	pathPtr, err := syscall.UTF16PtrFromString(icoPath)
	if err != nil {
		return
	}
	if hBig, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(pathPtr)), imageIcon, 64, 64, lrLoadFromFile); hBig != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, iconBig, hBig)
	}
	if hSmall, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(pathPtr)), imageIcon, 16, 16, lrLoadFromFile); hSmall != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, hSmall)
	}
}

// RunNativeWindow crée et exécute une vraie fenêtre Desktop Win32 appartenant à tunbox.exe
// avec WebView2 intégré (zéro navigateur web lancé, barre de titre sombre Windows 11, icône 2130).
// Bloque jusqu'à la fermeture de la fenêtre.
func RunNativeWindow(appURL, title, profileDir string, iconBytes []byte, registerClose func(func())) (bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		return false, err
	}

	var icoPath string
	if len(iconBytes) > 0 {
		p := filepath.Join(profileDir, "tunbox-2130.ico")
		if err := os.WriteFile(p, iconBytes, 0o644); err == nil {
			icoPath = p
		}
	}

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		DataPath:  profileDir,
		WindowOptions: webview2.WindowOptions{
			Title:  title,
			Width:  1360,
			Height: 860,
			Center: true,
		},
	})
	if w == nil {
		return false, fmt.Errorf("WebView2 Runtime indisponible sur ce PC")
	}
	defer w.Destroy()

	hwnd := uintptr(w.Window())
	applyDarkTitlebar(hwnd)
	applyWindowIcon(hwnd, icoPath)

	if registerClose != nil {
		registerClose(func() {
			w.Dispatch(func() {
				w.Terminate()
			})
		})
	}

	w.Navigate(appURL)
	w.Run()
	return true, nil
}

// LaunchAppHostFallback ouvre une fenêtre applicative isolée sans onglets ni barre d'adresse
// uniquement si WebView2 Runtime n'est pas installé sur un ancien Windows 10.
func LaunchAppHostFallback(appURL, profileDir string) (*exec.Cmd, error) {
	pf86 := os.Getenv("ProgramFiles(x86)")
	pf := os.Getenv("ProgramFiles")
	local := os.Getenv("LocalAppData")
	candidates := []string{
		filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(local, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
	}
	var bin string
	for _, p := range candidates {
		if p != "" {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				bin = p
				break
			}
		}
	}
	if bin == "" {
		return nil, fmt.Errorf("aucun moteur AppHost disponible")
	}
	_ = os.MkdirAll(profileDir, 0o755)
	cmd := exec.Command(bin,
		"--app="+appURL,
		"--user-data-dir="+profileDir,
		"--window-size=1360,860",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
	)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}
