// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package ui

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"tunbox/internal/hyperv"
	"tunbox/internal/native"
	"tunbox/internal/portable"
	"tunbox/internal/share"
	"tunbox/internal/vm"
	"tunbox/internal/winapp"
)

//go:embed web/*
var webFS embed.FS

// UnifiedVM fusionne les VMs Hyper-V natives et QEMU optionnelles dans une seule interface 2130.
type UnifiedVM struct {
	Ism           string    `json:"ism"`
	Engine        string    `json:"engine"` // "hyperv" ou "qemu"
	TypeOS        string    `json:"type_os"`
	Mokh          int       `json:"mokh"`
	DhakraMB      int       `json:"dhakra_mb"`
	DisqueGB      int       `json:"disque_gb"`
	DisquePath    string    `json:"disque_path"`
	DisqueReel    string    `json:"disque_reel"`
	ISO           string    `json:"iso"`
	Affichage     string    `json:"affichage"`
	CarteGraph    string    `json:"carte_graph"`
	Reseau        string    `json:"reseau"`
	SwitchName    string    `json:"switch_name"`
	PhysAdapter   string    `json:"phys_adapter"`
	VLANID        int       `json:"vlan_id"`
	MACAddress    string    `json:"mac_address"`
	MACSpoofing   bool      `json:"mac_spoofing"`
	Resolution    string    `json:"resolution"`
	Ports         string    `json:"ports"`
	DossierPartag string    `json:"dossier_partage"`
	Accel         string    `json:"accel"`
	ModeTurbo     bool      `json:"mode_turbo"`
	SecureBoot    bool      `json:"secure_boot"`
	NestedVirt    bool      `json:"nested_virt"`
	SandboxMode   bool      `json:"sandbox_mode"`
	Generation    int       `json:"generation"`
	Audio         bool      `json:"audio"`
	PortQMP       int       `json:"port_qmp"`
	Notes         string    `json:"notes"`
	Etat          string    `json:"etat"`
	EtatCode      string    `json:"etat_code"`
	CPUUsage      int       `json:"cpu_usage"`
	RAMAssignedMB int64     `json:"ram_assigned_mb"`
	Uptime        string    `json:"uptime"`
	CreeLe        time.Time `json:"cree_le"`
}

type FullDiagnostic struct {
	vm.Diagnostic
	HyperVCap hyperv.Capability `json:"hyperv_cap"`
}

type AppInfo struct {
	Version     string `json:"version"`
	DesktopMode bool   `json:"desktop_mode"`
	IsAdmin     bool   `json:"is_admin"`
	IsPortable  bool   `json:"is_portable"`
	DataDir     string `json:"data_dir"`
	RuntimeHost string `json:"runtime_host"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func openBrowser(url string) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}

func newSessionToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("création du jeton de session impossible: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// withLocalAuth protects the local control plane with a per-process capability.
// The initial loopback URL exchanges its bootstrap token for an HttpOnly cookie.
func withLocalAuth(next http.Handler, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") == token {
			http.SetCookie(w, &http.Cookie{
				Name: "tunbox_session", Value: token, Path: "/",
				HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 3600,
			})
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			cookie, cookieErr := r.Cookie("tunbox_session")
			headerToken := r.Header.Get("X-TunBox-Token")
			cookieOK := cookieErr == nil && cookie.Value == token
			if !cookieOK && headerToken != token {
				writeErr(w, http.StatusUnauthorized, "session TunBox invalide ou expirée")
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				origin := r.Header.Get("Origin")
				if origin != "" && origin != "null" && origin != "http://"+r.Host {
					writeErr(w, http.StatusForbidden, "origine HTTP refusée")
					return
				}
			}
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		}
		next.ServeHTTP(w, r)
	})
}

func listAllUnifiedVMs() ([]UnifiedVM, error) {
	out := make([]UnifiedVM, 0)

	if hvs, err := hyperv.GetAllStatus(); err == nil {
		for _, h := range hvs {
			out = append(out, UnifiedVM{
				Ism:           h.Ism,
				Engine:        "hyperv",
				TypeOS:        h.TypeOS,
				Mokh:          h.Mokh,
				DhakraMB:      h.DhakraMB,
				DisqueGB:      h.DisqueGB,
				DisquePath:    h.DisquePath,
				DisqueReel:    h.DisqueReel,
				ISO:           h.ISO,
				Affichage:     "Hyper-V Natif (vmconnect)",
				CarteGraph:    "Hyper-V Synthetic GPU",
				Reseau:        h.Reseau,
				SwitchName:    h.SwitchName,
				PhysAdapter:   h.PhysAdapter,
				VLANID:        h.VLANID,
				MACAddress:    h.MACAddress,
				MACSpoofing:   h.MACSpoofing,
				Resolution:    h.Resolution,
				Accel:         "Type 1 Natif (Hyper-V)",
				ModeTurbo:     true,
				SecureBoot:    h.SecureBoot,
				NestedVirt:    h.NestedVirt,
				SandboxMode:   h.SandboxMode,
				Generation:    h.Generation,
				Notes:         h.Notes,
				Etat:          h.Etat,
				EtatCode:      h.EtatCode,
				CPUUsage:      h.CPUUsage,
				RAMAssignedMB: h.RAMAssignedMB,
				Uptime:        h.Uptime,
				CreeLe:        h.CreeLe,
			})
		}
	}

	if qvms, err := vm.GetAllStatus(); err == nil {
		for _, q := range qvms {
			out = append(out, UnifiedVM{
				Ism:           q.Ism,
				Engine:        "qemu",
				TypeOS:        q.TypeOS,
				Mokh:          q.Mokh,
				DhakraMB:      q.DhakraMB,
				DisqueGB:      q.DisqueGB,
				DisquePath:    q.DisquePath,
				DisqueReel:    q.DisqueReel,
				ISO:           q.ISO,
				Affichage:     q.Affichage,
				CarteGraph:    q.CarteGraph,
				Reseau:        q.Reseau,
				MACAddress:    q.MACAddress,
				Ports:         q.Ports,
				DossierPartag: q.DossierPartag,
				Accel:         q.Accel,
				ModeTurbo:     q.ModeTurbo,
				Audio:         q.Audio,
				PortQMP:       q.PortQMP,
				Notes:         q.Notes,
				Etat:          q.Etat,
				EtatCode:      q.EtatCode,
				CreeLe:        q.CreeLe,
			})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Engine != out[j].Engine {
			return out[i].Engine == "hyperv"
		}
		return strings.ToLower(out[i].Ism) < strings.ToLower(out[j].Ism)
	})
	return out, nil
}

func Serve(port int, desktopMode bool, openUI bool) error {
	sessionToken, err := newSessionToken()
	if err != nil {
		return err
	}
	var (
		quitCh        = make(chan struct{}, 1)
		closeMu       sync.Mutex
		closeNativeFn func()
		runtimeHost   = "Fenêtre Native Win32 (WebView2)"
	)
	triggerQuit := func() {
		closeMu.Lock()
		fn := closeNativeFn
		closeMu.Unlock()
		if fn != nil {
			fn()
		}
		select {
		case quitCh <- struct{}{}:
		default:
		}
	}

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	fsHandler := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
		fsHandler.ServeHTTP(w, r)
	})
	mux.HandleFunc("/api/app/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, AppInfo{
			Version:     "5.0.0-Kerkennah",
			DesktopMode: desktopMode,
			IsAdmin:     winapp.IsAdmin(),
			IsPortable:  portable.IsPortable(),
			DataDir:     portable.DataRoot(),
			RuntimeHost: runtimeHost,
		})
	})

	mux.HandleFunc("/api/app/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/app/quit", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("immediate") == "1" {
			writeJSON(w, http.StatusOK, map[string]string{"status": "bye"})
			go func() {
				time.Sleep(120 * time.Millisecond)
				triggerQuit()
			}()
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("/api/diag", func(w http.ResponseWriter, r *http.Request) {
		diag := FullDiagnostic{
			Diagnostic: vm.RunDiagnostic(),
			HyperVCap:  hyperv.CheckCapability(),
		}
		writeJSON(w, http.StatusOK, diag)
	})

	// --- TunCore Native Silicium (WHPX direct) ---
	mux.HandleFunc("/api/native/cap", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, native.CheckCapability())
	})
	mux.HandleFunc("/api/native/run", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		var req struct {
			Iterations uint32 `json:"iterations"`
			BinPath    string `json:"bin_path"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		res := native.RunNativeGuest(req.Iterations, req.BinPath)
		status := http.StatusOK
		if !res.Success {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, res)
	})
	mux.HandleFunc("/api/native/linux/assets", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, native.GetLinuxAssets())
	})
	mux.HandleFunc("/api/native/linux/download", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		assets, err := native.DownloadAlpineAssets()
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, assets)
	})
	mux.HandleFunc("/api/native/linux/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		var cfg native.LinuxBootConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeErr(w, http.StatusBadRequest, "Données ghaltin: "+err.Error())
			return
		}
		if err := native.StartLinuxVM(cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "mriguel"})
	})
	mux.HandleFunc("/api/native/linux/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		if err := native.StopLinuxVM(); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "stopped"})
	})
	mux.HandleFunc("/api/native/linux/input", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		var req struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Données ghaltin")
			return
		}
		if err := native.SendLinuxInput(req.Text); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
	})

	// --- v5.0 Kerkennah Silicon Core : Framebuffer Linéaire + i8042 PS/2 + Disque VirtIO-Blk ---
	mux.HandleFunc("/api/native/linux/screen", func(w http.ResponseWriter, r *http.Request) {
		fps, _ := strconv.Atoi(r.URL.Query().Get("fps"))
		_ = native.StreamNativeFramebuffer(r.Context(), w, fps)
	})

	mux.HandleFunc("/api/native/linux/key", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST requis")
			return
		}
		var req struct {
			Scancodes []int `json:"scancodes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "payload invalide")
			return
		}
		bytes := make([]byte, 0, len(req.Scancodes))
		for _, sc := range req.Scancodes {
			bytes = append(bytes, byte(sc&0xFF))
		}
		if err := native.SendLinuxScancodes(bytes); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/native/linux/mouse", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST requis")
			return
		}
		var req struct {
			Buttons int `json:"buttons"`
			DX      int `json:"dx"`
			DY      int `json:"dy"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "payload souris invalide")
			return
		}
		if req.DX < -127 {
			req.DX = -127
		} else if req.DX > 127 {
			req.DX = 127
		}
		if req.DY < -127 {
			req.DY = -127
		} else if req.DY > 127 {
			req.DY = 127
		}
		if err := native.SendLinuxMouse(byte(req.Buttons&0x07), int8(req.DX), int8(req.DY)); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/native/disk", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var req struct {
				SizeMB int64 `json:"size_mb"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.SizeMB <= 0 {
				req.SizeMB = 1024
			}
			info, err := native.CreateOrResizeNativeDisk(req.SizeMB)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, info)
			return
		}
		writeJSON(w, http.StatusOK, native.GetNativeDiskInfo())
	})

	mux.HandleFunc("/api/native/linux/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, native.GetLinuxStatus())
	})

	// --- VMs Unifiées (Hyper-V Natif en 1er + QEMU en option) ---
	mux.HandleFunc("/api/vms", func(w http.ResponseWriter, r *http.Request) {
		vms, err := listAllUnifiedVMs()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, vms)
	})

	mux.HandleFunc("/api/vms/create", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		var req struct {
			Engine        string `json:"engine"`
			Ism           string `json:"ism"`
			TypeOS        string `json:"type_os"`
			Mokh          int    `json:"mokh"`
			DhakraMB      int    `json:"dhakra_mb"`
			DisqueGB      int    `json:"disque_gb"`
			ISO           string `json:"iso"`
			Affichage     string `json:"affichage"`
			CarteGraph    string `json:"carte_graph"`
			Reseau        string `json:"reseau"`
			SwitchName    string `json:"switch_name"`
			PhysAdapter   string `json:"phys_adapter"`
			VLANID        int    `json:"vlan_id"`
			MACAddress    string `json:"mac_address"`
			MACSpoofing   bool   `json:"mac_spoofing"`
			Resolution    string `json:"resolution"`
			Ports         string `json:"ports"`
			DossierPartag string `json:"dossier_partage"`
			Accel         string `json:"accel"`
			ModeTurbo     bool   `json:"mode_turbo"`
			Notes         string `json:"notes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Données ghaltin: "+err.Error())
			return
		}
		req.Ism = strings.TrimSpace(req.Ism)
		if err := vm.ValidateName(req.Ism); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		// Éviter collision de noms entre Hyper-V et QEMU
		if hyperv.Exists(req.Ism) {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("famma déjà VM Hyper-V b ism '%s'", req.Ism))
			return
		}
		if _, err := vm.LoadConfig(req.Ism); err == nil {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("famma déjà VM QEMU b ism '%s'", req.Ism))
			return
		}

		if req.Engine == "" {
			req.Engine = "hyperv"
		}

		if req.Engine == "hyperv" {
			created, err := hyperv.CreateVM(hyperv.Config{
				Ism:         req.Ism,
				TypeOS:      req.TypeOS,
				Mokh:        req.Mokh,
				DhakraMB:    req.DhakraMB,
				DisqueGB:    req.DisqueGB,
				ISO:         req.ISO,
				Reseau:      req.Reseau,
				SwitchName:  req.SwitchName,
				PhysAdapter: req.PhysAdapter,
				VLANID:      req.VLANID,
				MACAddress:  req.MACAddress,
				MACSpoofing: req.MACSpoofing,
				Resolution:  req.Resolution,
				Notes:       req.Notes,
			})
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, created)
			return
		}

		created, err := vm.CreateVM(vm.Config{
			Ism:           req.Ism,
			TypeOS:        req.TypeOS,
			Mokh:          req.Mokh,
			DhakraMB:      req.DhakraMB,
			DisqueGB:      req.DisqueGB,
			ISO:           req.ISO,
			Affichage:     req.Affichage,
			CarteGraph:    req.CarteGraph,
			Reseau:        req.Reseau,
			MACAddress:    req.MACAddress,
			Ports:         req.Ports,
			DossierPartag: req.DossierPartag,
			Accel:         req.Accel,
			ModeTurbo:     req.ModeTurbo,
			Notes:         req.Notes,
		})
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, created)
	})

	mux.HandleFunc("/api/vms/update", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		var req UnifiedVM
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Données ghaltin")
			return
		}
		if hyperv.Exists(req.Ism) {
			updated, err := hyperv.UpdateVM(req.Ism, req.Mokh, req.DhakraMB, req.ISO, req.Reseau, req.SwitchName, req.PhysAdapter, req.VLANID, req.MACAddress, req.MACSpoofing, req.Resolution, req.Notes, req.SecureBoot)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, updated)
			return
		}
		updated, err := vm.UpdateVM(req.Ism, vm.Config{
			Ism:           req.Ism,
			TypeOS:        req.TypeOS,
			Mokh:          req.Mokh,
			DhakraMB:      req.DhakraMB,
			ISO:           req.ISO,
			Affichage:     req.Affichage,
			CarteGraph:    req.CarteGraph,
			Reseau:        req.Reseau,
			MACAddress:    req.MACAddress,
			Ports:         req.Ports,
			DossierPartag: req.DossierPartag,
			Accel:         req.Accel,
			ModeTurbo:     req.ModeTurbo,
			Audio:         req.Audio,
			Notes:         req.Notes,
		})
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})

	mux.HandleFunc("/api/vms/eject", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		ism := r.URL.Query().Get("ism")
		if hyperv.Exists(ism) {
			updated, err := hyperv.EjectISO(ism)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, updated)
			return
		}
		updated, err := vm.EjectISO(ism)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})

	mux.HandleFunc("/api/vms/resize", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		var req struct {
			Ism     string `json:"ism"`
			ExtraGB int    `json:"extra_gb"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Données ghaltin")
			return
		}
		if hyperv.Exists(req.Ism) {
			updated, err := hyperv.ResizeDisk(req.Ism, req.ExtraGB)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, updated)
			return
		}
		updated, err := vm.ResizeDisk(req.Ism, req.ExtraGB)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})

	mux.HandleFunc("/api/vms/clone", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		var req struct {
			Source string `json:"source"`
			Cible  string `json:"cible"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Données ghaltin")
			return
		}
		if hyperv.Exists(req.Source) {
			cfg, err := hyperv.CloneVM(req.Source, req.Cible)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, cfg)
			return
		}
		cfg, err := vm.CloneVM(req.Source, req.Cible)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, cfg)
	})

	mux.HandleFunc("/api/vms/action", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		cmd := strings.TrimSpace(r.URL.Query().Get("cmd"))
		ism := strings.TrimSpace(r.URL.Query().Get("ism"))
		if ism == "" {
			writeErr(w, http.StatusBadRequest, "ism el VM manquant")
			return
		}

		var err error
		if hyperv.Exists(ism) {
			switch cmd {
			case "khaddem":
				err = hyperv.StartVM(ism)
			case "ecran":
				err = hyperv.OpenConsole(ism)
			case "wa9ef":
				err = hyperv.StopVM(ism, false)
			case "force":
				err = hyperv.StopVM(ism, true)
			case "pause":
				err = hyperv.PauseVM(ism)
			case "kammel":
				err = hyperv.ResumeVM(ism)
			case "3awed":
				err = hyperv.RebootVM(ism)
			case "fassakh":
				err = hyperv.DeleteVM(ism)
			default:
				err = fmt.Errorf("commande '%s' mouch ma3roufa", cmd)
			}
		} else {
			switch cmd {
			case "khaddem":
				err = vm.StartVM(ism, false)
			case "khaddem_vnc":
				err = vm.StartVM(ism, true)
			case "wa9ef":
				err = vm.StopVM(ism, false)
			case "force":
				err = vm.StopVM(ism, true)
			case "pause":
				err = vm.PauseVM(ism)
			case "kammel":
				err = vm.ResumeVM(ism)
			case "3awed":
				err = vm.RebootVM(ism)
			case "fassakh":
				err = vm.DeleteVM(ism)
			default:
				err = fmt.Errorf("commande '%s' mouch ma3roufa", cmd)
			}
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "mriguel"})
	})

	mux.HandleFunc("/api/snapshots", func(w http.ResponseWriter, r *http.Request) {
		ism := r.URL.Query().Get("ism")
		switch r.Method {
		case http.MethodGet:
			if hyperv.Exists(ism) {
				snaps, err := hyperv.ListSnapshots(ism)
				if err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, snaps)
				return
			}
			snaps, err := vm.ListSnapshots(ism)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, snaps)
		case http.MethodPost:
			var req struct {
				Ism    string `json:"ism"`
				Action string `json:"action"`
				Tag    string `json:"tag"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeErr(w, http.StatusBadRequest, "Données ghaltin")
				return
			}
			var err error
			if hyperv.Exists(req.Ism) {
				switch req.Action {
				case "create":
					err = hyperv.CreateSnapshot(req.Ism, req.Tag)
				case "restore":
					err = hyperv.RestoreSnapshot(req.Ism, req.Tag)
				case "delete":
					err = hyperv.DeleteSnapshot(req.Ism, req.Tag)
				default:
					err = fmt.Errorf("action snapshot ghalta")
				}
			} else {
				switch req.Action {
				case "create":
					err = vm.CreateSnapshot(req.Ism, req.Tag)
				case "restore":
					err = vm.RestoreSnapshot(req.Ism, req.Tag)
				case "delete":
					err = vm.DeleteSnapshot(req.Ism, req.Tag)
				default:
					err = fmt.Errorf("action snapshot ghalta")
				}
			}
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "mriguel"})
		default:
			writeErr(w, http.StatusMethodNotAllowed, "GET walla POST barka")
		}
	})

	// --- Écran VM Intégré dans TunBox (Hyper-V WMI Live + QEMU VNC RFB) ---
	mux.HandleFunc("/api/vms/screen/stream", func(w http.ResponseWriter, r *http.Request) {
		ism := r.URL.Query().Get("ism")
		if ism == "" {
			writeErr(w, http.StatusBadRequest, "ism manquant")
			return
		}
		maxW, _ := strconv.Atoi(r.URL.Query().Get("w"))
		fps, _ := strconv.Atoi(r.URL.Query().Get("fps"))
		if hyperv.Exists(ism) {
			if err := hyperv.StreamMJPEG(r.Context(), w, ism, maxW, fps); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
			}
			return
		}
		if err := vm.StreamQEMUMJPEG(r.Context(), w, ism, fps); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
		}
	})

	mux.HandleFunc("/api/vms/screen/input", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		ism := r.URL.Query().Get("ism")
		var ev hyperv.InputEvent
		if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
			writeErr(w, http.StatusBadRequest, "input invalide")
			return
		}
		if hyperv.Exists(ism) {
			if err := hyperv.SendInput(ism, ev); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
		if err := vm.SendQEMUInput(ism, ev.Type, ev.NX, ev.NY, ev.Button, ev.DeltaY, ev.Key, ev.Code, ev.Text); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	// --- v4.0 : Sélecteur natif de fichier ISO (comdlg32.dll) ---
	mux.HandleFunc("/api/pick-iso", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		path, err := winapp.PickISOFile()
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"path": path})
	})

	// --- v4.0 : Inventaire Réseau Hôte (Switches Hyper-V + Cartes Wi-Fi/Ethernet) ---
	mux.HandleFunc("/api/network/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, hyperv.ListNetworkInfo())
	})

	// --- v4.0 : Statut matériel temps réel Clavier/Souris de l'écran intégré ---
	mux.HandleFunc("/api/vms/screen/status", func(w http.ResponseWriter, r *http.Request) {
		ism := r.URL.Query().Get("ism")
		if hyperv.Exists(ism) {
			writeJSON(w, http.StatusOK, hyperv.GetInputStatus(ism))
			return
		}
		writeJSON(w, http.StatusOK, hyperv.InputStatus{Ready: true, KeyboardOK: true, MouseOK: true, AbsoluteMouse: true})
	})

	// --- v4.0 : Presse-Papiers Windows Natif -> VM ---
	mux.HandleFunc("/api/clipboard/paste", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		ism := r.URL.Query().Get("ism")
		if ism == "" {
			writeErr(w, http.StatusBadRequest, "ism manquant")
			return
		}
		txt, err := winapp.GetClipboardText()
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.TrimSpace(txt) == "" {
			writeErr(w, http.StatusBadRequest, "Le presse-papiers Windows est vide.")
			return
		}
		if hyperv.Exists(ism) {
			if err := hyperv.SendInput(ism, hyperv.InputEvent{Type: "text", Text: txt}); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
		} else {
			if err := vm.SendQEMUInput(ism, "text", 0, 0, 0, 0, "", "", txt); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "chars": len(txt)})
	})

	// --- v4.0 : Compactage Disque VHDX ---
	mux.HandleFunc("/api/vms/compact", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		ism := r.URL.Query().Get("ism")
		if !hyperv.Exists(ism) {
			writeErr(w, http.StatusBadRequest, "Le compactage VHDX est spécifique aux VMs Hyper-V.")
			return
		}
		msg, err := hyperv.CompactDisk(ism)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": msg})
	})

	// --- v4.0 : Mode Sandbox & Isolation Sécurité ---
	mux.HandleFunc("/api/vms/sandbox", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		var req struct {
			Ism    string `json:"ism"`
			Action string `json:"action"` // "isolate", "connect", "snapshot", "reset"
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Données invalides")
			return
		}
		if !hyperv.Exists(req.Ism) {
			writeErr(w, http.StatusBadRequest, "Contrôle Sandbox instantané disponible sur les VMs Hyper-V.")
			return
		}
		switch req.Action {
		case "isolate":
			cfg, err := hyperv.SetNetworkIsolation(req.Ism, true)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, cfg)
		case "connect":
			cfg, err := hyperv.SetNetworkIsolation(req.Ism, false)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, cfg)
		case "snapshot":
			if err := hyperv.SandboxSnapshot(req.Ism); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "mriguel"})
		case "reset":
			if err := hyperv.ResetSandbox(req.Ism); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "mriguel"})
		default:
			writeErr(w, http.StatusBadRequest, "action sandbox inconnue")
		}
	})

	// --- v4.0 : Virtualisation Imbriquée (Nested Virt pour Docker/KVM) ---
	mux.HandleFunc("/api/vms/nested", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		var req struct {
			Ism     string `json:"ism"`
			Enabled bool   `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Données invalides")
			return
		}
		cfg, err := hyperv.SetNestedVirtualization(req.Ism, req.Enabled)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, cfg)
	})

	// --- v4.0 : Mode Session Avancée (Audio + RDP + Presse-papiers vmconnect) ---
	mux.HandleFunc("/api/vms/enhanced", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		ism := r.URL.Query().Get("ism")
		if err := hyperv.EnableEnhancedSession(ism); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "mriguel"})
	})

	// --- v4.0 : TunShare (Pont Partage Fichiers & Presse-Papiers Hôte <-> VM) ---
	mux.HandleFunc("/api/share/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, share.GetStatus())
	})

	mux.HandleFunc("/api/share/toggle", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		var req struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Données invalides")
			return
		}
		st, err := share.SetEnabled(req.Enabled)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("/api/share/files", func(w http.ResponseWriter, r *http.Request) {
		files, err := share.ListFiles()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, files)
	})

	mux.HandleFunc("/api/share/upload", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		if err := r.ParseMultipartForm(512 << 20); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			writeErr(w, http.StatusBadRequest, "fichier manquant")
			return
		}
		defer f.Close()
		saved, err := share.SaveUpload(hdr.Filename, f)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"saved": saved})
	})

	mux.HandleFunc("/api/share/download", func(w http.ResponseWriter, r *http.Request) {
		p, err := share.FilePath(r.URL.Query().Get("name"))
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		http.ServeFile(w, r, p)
	})

	mux.HandleFunc("/api/share/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		name := r.URL.Query().Get("name")
		if err := share.DeleteFile(name); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "mriguel"})
	})

	mux.HandleFunc("/api/share/open-folder", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		if err := winapp.OpenFolderInExplorer(share.ShareDir()); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "mriguel"})
	})

	// --- v4.1 : Détection automatique IPv4 de la VM (pour SSH / RDP / TunShare) ---
	mux.HandleFunc("/api/vms/ip", func(w http.ResponseWriter, r *http.Request) {
		ism := strings.TrimSpace(r.URL.Query().Get("ism"))
		if ism == "" {
			writeErr(w, http.StatusBadRequest, "ism manquant")
			return
		}
		if hyperv.Exists(ism) {
			ips, err := hyperv.GetGuestIPs(ism)
			if err != nil {
				writeJSON(w, http.StatusOK, map[string]any{"ips": []string{}, "error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ips": ips})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ips": []string{"127.0.0.1"}})
	})

	// --- v5.0 Kerkennah : Télémétrie Matérielle Hôte Directe (kernel32.dll · 0% PowerShell) ---
	mux.HandleFunc("/api/host/telemetry", func(w http.ResponseWriter, r *http.Request) {
		mem := winapp.GetHostMemory()
		writeJSON(w, http.StatusOK, map[string]any{
			"edition":   "TunBox Studio 5.0 Kerkennah",
			"os":        runtime.GOOS,
			"arch":      runtime.GOARCH,
			"cpu_cores": runtime.NumCPU(),
			"memory":    mem,
			"is_admin":  winapp.IsAdmin(),
			"portable":  portable.IsPortable(),
		})
	})

	// --- v5.0 Kerkennah : Export Blueprint Portable (.tunbox.json) ---
	mux.HandleFunc("/api/vms/export", func(w http.ResponseWriter, r *http.Request) {
		ism := strings.TrimSpace(r.URL.Query().Get("ism"))
		if ism == "" {
			writeErr(w, http.StatusBadRequest, "ism manquant")
			return
		}
		var payload any
		if hyperv.Exists(ism) {
			cfg, err := hyperv.LoadConfig(ism)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			payload = map[string]any{
				"schema":    "tunbox.blueprint/v5.0-kerkennah",
				"exported":  time.Now().Format(time.RFC3339),
				"engine":    "hyperv",
				"blueprint": cfg,
			}
		} else {
			cfg, err := vm.LoadConfig(ism)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			payload = map[string]any{
				"schema":    "tunbox.blueprint/v5.0-kerkennah",
				"exported":  time.Now().Format(time.RFC3339),
				"engine":    "qemu",
				"blueprint": cfg,
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", ism+"-kerkennah-blueprint.tunbox.json"))
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
	})

	mux.HandleFunc("/api/logs", func(w http.ResponseWriter, r *http.Request) {
		ism := r.URL.Query().Get("ism")
		if hyperv.Exists(ism) {
			logs, err := hyperv.ReadLogs(ism)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"logs": logs})
			return
		}
		logs, err := vm.ReadLogs(ism)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"logs": logs})
	})

	var ln net.Listener
	if port <= 0 {
		l, lerr := net.Listen("tcp", "127.0.0.1:0")
		if lerr != nil {
			return fmt.Errorf("ma najjamtech n7el port local: %w", lerr)
		}
		ln = l
	} else {
		chosenPort := port
		for i := 0; i < 10; i++ {
			l, lerr := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", chosenPort))
			if lerr == nil {
				ln = l
				break
			}
			chosenPort++
		}
		if ln == nil {
			return fmt.Errorf("ma l9itech port libre mel %d lel %d", port, chosenPort)
		}
	}

	actualPort := ln.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://127.0.0.1:%d/?token=%s", actualPort, sessionToken)
	httpSrv := &http.Server{
		Handler:           withLocalAuth(mux, sessionToken),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}

	// Démarrer le serveur HTTP immédiatement AVANT d'ouvrir la fenêtre Desktop
	errCh := make(chan error, 1)
	go func() {
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	if desktopMode && runtime.GOOS == "windows" {
		profileDir := portable.SubDir("ui-runtime")
		icoBytes, _ := webFS.ReadFile("web/favicon.ico")
		runtimeHost = "Fenêtre Native Win32 (WebView2)"

		ok, nativeErr := winapp.RunNativeWindow(
			url,
			"TunBox Studio 5.0 Kerkennah — Hyperviseur Tri-Moteur Pro & Portable",
			profileDir,
			icoBytes,
			func(fn func()) {
				closeMu.Lock()
				closeNativeFn = fn
				closeMu.Unlock()
			},
		)
		if ok {
			hyperv.StopAllWorkers()
			_ = native.StopLinuxVM()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = httpSrv.Shutdown(ctx)
			return nil
		}

		// Repli Niveau 2 : fenêtre isolée AppHost (sans onglets ni barre d'adresse) si WebView2 Runtime manque
		if cmd, fbErr := winapp.LaunchAppHostFallback(url, portable.SubDir("ui-apphost")); fbErr == nil {
			runtimeHost = "Fenêtre Isolée AppHost"
			go func() {
				_ = cmd.Wait()
				triggerQuit()
			}()
		} else {
			// Repli ultime : navigateur système
			desktopMode = false
			runtimeHost = "Fallback Navigateur (" + fmt.Sprint(nativeErr) + ")"
			go func() {
				time.Sleep(250 * time.Millisecond)
				openBrowser(url)
			}()
		}
	} else {
		runtimeHost = "Navigateur Web"
		fmt.Println("==================================================================")
		fmt.Println("   TunBox Studio 5.0 Kerkennah [DESKTOP PORTABLE 2130] — Tri-Engine        ")
		fmt.Println("   Hyper-V Natif (Type 1) · TunCore WHPX · QEMU Turbo (Option)    ")
		fmt.Println("==================================================================")
		fmt.Printf("[MRIGUEL] Interface 7adhra 3la : %s\n", url)
		fmt.Printf("[PORTABLE] Dossier données      : %s\n", portable.DataRoot())
		if openUI {
			go func() {
				time.Sleep(250 * time.Millisecond)
				openBrowser(url)
			}()
		}
	}

	select {
	case err := <-errCh:
		return err
	case <-quitCh:
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
		return nil
	}
}
