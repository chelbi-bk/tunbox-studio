//go:build windows

// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package winapp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/jchv/go-webview2"
)

var (
	modShell32                = syscall.NewLazyDLL("shell32.dll")
	modUser32                 = syscall.NewLazyDLL("user32.dll")
	modKernel32               = syscall.NewLazyDLL("kernel32.dll")
	modDwmapi                 = syscall.NewLazyDLL("dwmapi.dll")
	modComdlg32               = syscall.NewLazyDLL("comdlg32.dll")
	procIsUserAnAdmin         = modShell32.NewProc("IsUserAnAdmin")
	procShellExecuteW         = modShell32.NewProc("ShellExecuteW")
	procMessageBoxW           = modUser32.NewProc("MessageBoxW")
	procLoadImageW            = modUser32.NewProc("LoadImageW")
	procSendMessageW          = modUser32.NewProc("SendMessageW")
	procSystemParametersInfoW = modUser32.NewProc("SystemParametersInfoW")
	procSetWindowPos          = modUser32.NewProc("SetWindowPos")
	procShowWindow            = modUser32.NewProc("ShowWindow")
	procOpenClipboard         = modUser32.NewProc("OpenClipboard")
	procCloseClipboard        = modUser32.NewProc("CloseClipboard")
	procEmptyClipboard        = modUser32.NewProc("EmptyClipboard")
	procGetClipboardData      = modUser32.NewProc("GetClipboardData")
	procSetClipboardData      = modUser32.NewProc("SetClipboardData")
	procAttachConsole         = modKernel32.NewProc("AttachConsole")
	procCreateMutexW          = modKernel32.NewProc("CreateMutexW")
	procGlobalMemoryStatusEx  = modKernel32.NewProc("GlobalMemoryStatusEx")
	procGlobalAlloc           = modKernel32.NewProc("GlobalAlloc")
	procGlobalLock            = modKernel32.NewProc("GlobalLock")
	procGlobalUnlock          = modKernel32.NewProc("GlobalUnlock")
	procDwmSetWindowAttr      = modDwmapi.NewProc("DwmSetWindowAttribute")
	procGetOpenFileNameW      = modComdlg32.NewProc("GetOpenFileNameW")
)

const (
	attachParentProcess  = ^uintptr(0)
	swShowNormal         = 1
	swShowMaximized      = 3
	mbIconError          = 0x00000010
	imageIcon            = 1
	lrLoadFromFile       = 0x00000010
	wmSetIcon            = 0x0080
	iconSmall            = 0
	iconBig              = 1
	dwmwaImmersiveDark20 = 20
	dwmwaImmersiveDark19 = 19
	spiGetWorkArea       = 0x0030
	swpNoZOrder          = 0x0004
	cfUnicodeText        = 13
	gmemMoveable         = 0x0002
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// getWorkArea retourne la zone utile de l'écran principal (hors barre des tâches Windows).
func getWorkArea() (left, top, width, height int) {
	var r winRect
	ret, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0)
	if ret != 0 && r.Right > r.Left && r.Bottom > r.Top {
		return int(r.Left), int(r.Top), int(r.Right - r.Left), int(r.Bottom - r.Top)
	}
	return 0, 0, 1280, 720
}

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

// AttachParentConsole rattache stdout/stderr au terminal parent pour les commandes CLI.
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

// ShowErrorDialog affiche une boîte de dialogue Windows native en cas d'erreur critique.
func ShowErrorDialog(title, msg string) {
	tPtr, _ := syscall.UTF16PtrFromString(title)
	mPtr, _ := syscall.UTF16PtrFromString(msg)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), mbIconError)
}

// OpenFolderInExplorer ouvre un dossier directement dans l'Explorateur Windows.
func OpenFolderInExplorer(dir string) error {
	_ = os.MkdirAll(dir, 0o755)
	return exec.Command("explorer.exe", dir).Start()
}

// GetClipboardText lit le texte Unicode du presse-papiers Windows natif.
func GetClipboardText() (string, error) {
	r, _, _ := procOpenClipboard.Call(0)
	if r == 0 {
		return "", fmt.Errorf("presse-papiers Windows occupé")
	}
	defer procCloseClipboard.Call()

	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil
	}
	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 {
		return "", nil
	}
	defer procGlobalUnlock.Call(h)

	var u16 []uint16
	const maxChars = 65536
	for i := 0; i < maxChars; i++ {
		ch := *(*uint16)(unsafe.Pointer(ptr + uintptr(i)*2))
		if ch == 0 {
			break
		}
		u16 = append(u16, ch)
	}
	return string(utf16.Decode(u16)), nil
}

// SetClipboardText écrit du texte Unicode dans le presse-papiers Windows natif.
func SetClipboardText(text string) error {
	r, _, _ := procOpenClipboard.Call(0)
	if r == 0 {
		return fmt.Errorf("impossible d'ouvrir le presse-papiers Windows")
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()

	u16 := utf16.Encode([]rune(text))
	u16 = append(u16, 0)
	byteLen := uintptr(len(u16) * 2)

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return fmt.Errorf("allocation mémoire presse-papiers échouée")
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return fmt.Errorf("verrouillage mémoire presse-papiers échoué")
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(u16))
	copy(dst, u16)
	procGlobalUnlock.Call(hMem)

	res, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem)
	if res == 0 {
		return fmt.Errorf("écriture presse-papiers échouée")
	}
	return nil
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

// RunNativeWindow crée la fenêtre Desktop Win32 (WebView2) parfaitement ajustée à l'écran
// (zone utile détectée + barre de titre sombre toujours visible + démarrage maximisé propre).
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

	// Calculer une taille restaurée strictement contenue dans la zone utile (évite tout dépassement en haut !)
	waLeft, waTop, waW, waH := getWorkArea()
	winW := waW - 60
	if winW > 1320 {
		winW = 1320
	}
	if winW < 920 {
		winW = waW - 16
	}
	winH := waH - 60
	if winH > 820 {
		winH = 820
	}
	if winH < 560 {
		winH = waH - 16
	}

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		DataPath:  profileDir,
		WindowOptions: webview2.WindowOptions{
			Title:  title,
			Width:  uint(winW),
			Height: uint(winH),
			Center: false,
		},
	})
	if w == nil {
		return false, fmt.Errorf("WebView2 Runtime indisponible sur ce PC")
	}
	defer w.Destroy()

	hwnd := uintptr(w.Window())
	// Positionner la fenêtre restaurée proprement au centre de la zone utile (jamais hors écran en haut)
	posX := waLeft + (waW-winW)/2
	posY := waTop + (waH-winH)/2
	if posY < waTop {
		posY = waTop
	}
	procSetWindowPos.Call(hwnd, 0, uintptr(posX), uintptr(posY), uintptr(winW), uintptr(winH), swpNoZOrder)

	applyDarkTitlebar(hwnd)
	applyWindowIcon(hwnd, icoPath)
	// Maximiser proprement dès l'ouverture pour s'ajuster à 100% de l'écran avec la barre du haut visible
	procShowWindow.Call(hwnd, swShowMaximized)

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

// LaunchAppHostFallback ouvre une fenêtre applicative isolée si WebView2 Runtime manque sur un ancien PC.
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
		"--start-maximized",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
	)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        unsafe.Pointer
	dwReserved        uint32
	flagsEx           uint32
}

// PickISOFile ouvre le sélecteur de fichier natif Windows (comdlg32.dll) pour choisir une image .iso.
func PickISOFile() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	filterStr := "Images ISO (*.iso)\x00*.iso\x00Tous les fichiers (*.*)\x00*.*\x00\x00"
	filterU16 := utf16.Encode([]rune(filterStr))
	titlePtr, _ := syscall.UTF16PtrFromString("TunBox Studio 5.0 Kerkennah — Choisir une image disque (.iso)")

	fileBuf := make([]uint16, 4096)
	var ofn openFileNameW
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.lpstrFilter = &filterU16[0]
	ofn.nFilterIndex = 1
	ofn.lpstrFile = &fileBuf[0]
	ofn.nMaxFile = uint32(len(fileBuf))
	ofn.lpstrTitle = titlePtr
	// OFN_FILEMUSTEXIST (0x1000) | OFN_PATHMUSTEXIST (0x0800) | OFN_NOCHANGEDIR (0x0008) | OFN_EXPLORER (0x00080000)
	ofn.flags = 0x00081808

	r1, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r1 == 0 {
		return "", nil
	}
	return syscall.UTF16ToString(fileBuf), nil
}

var singleInstanceMutex uintptr

// AcquireSingleInstanceMutex empêche l'ouverture de deux fenêtres TunBox Studio simultanées (ex: double-clic rapide ou élévation UAC).
func AcquireSingleInstanceMutex() bool {
	if singleInstanceMutex != 0 {
		return true
	}
	namePtr, err := syscall.UTF16PtrFromString(`Local\TunBoxStudioV50KerkennahSingleInstance`)
	if err != nil {
		return true
	}
	h, _, callErr := procCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(namePtr)))
	if h == 0 {
		return true
	}
	// ERROR_ALREADY_EXISTS = 183
	if errno, ok := callErr.(syscall.Errno); ok && errno == 183 {
		return false
	}
	singleInstanceMutex = h
	return true
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// HostMemoryInfo expose l'état mémoire réel du PC hôte via kernel32.dll (0% PowerShell).
type HostMemoryInfo struct {
	TotalMB     uint64 `json:"total_mb"`
	AvailMB     uint64 `json:"avail_mb"`
	UsedMB      uint64 `json:"used_mb"`
	UsedPercent uint32 `json:"used_percent"`
}

// GetHostMemory lit la RAM physique totale et disponible directement via GlobalMemoryStatusEx.
func GetHostMemory() HostMemoryInfo {
	var ms memoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	r1, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms)))
	if r1 == 0 {
		return HostMemoryInfo{}
	}
	tot := ms.TotalPhys / (1024 * 1024)
	avail := ms.AvailPhys / (1024 * 1024)
	var used uint64
	if tot > avail {
		used = tot - avail
	}
	return HostMemoryInfo{
		TotalMB:     tot,
		AvailMB:     avail,
		UsedMB:      used,
		UsedPercent: ms.MemoryLoad,
	}
}
