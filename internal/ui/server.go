package ui

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"context"
	"sync"
	"time"

	"tunbox/internal/hyperv"
	"tunbox/internal/portable"
	"tunbox/internal/winapp"
	"tunbox/internal/native"
	"tunbox/internal/vm"
)

//go:embed web/*
var webFS embed.FS

// UnifiedVM fusionne les VMs Hyper-V natives et QEMU optionnelles dans une seule interface 2130.
type UnifiedVM struct {
	Ism           string    `json:"ism"`
	Engine        string    `json:"engine"`          // "hyperv" ou "qemu"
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
	Ports         string    `json:"ports"`
	DossierPartag string    `json:"dossier_partage"`
	Accel         string    `json:"accel"`
	ModeTurbo     bool      `json:"mode_turbo"`
	SecureBoot    bool      `json:"secure_boot"`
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
				Accel:         "Type 1 Natif (Hyper-V)",
				ModeTurbo:     true,
				SecureBoot:    h.SecureBoot,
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
	mux.Handle("/", http.FileServer(http.FS(sub)))
	mux.HandleFunc("/api/app/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, AppInfo{
			Version:     "3.2.0-NativeDesktop",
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
		writeJSON(w, http.StatusOK, map[string]string{"status": "mreiguel"})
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
				Ism:      req.Ism,
				TypeOS:   req.TypeOS,
				Mokh:     req.Mokh,
				DhakraMB: req.DhakraMB,
				DisqueGB: req.DisqueGB,
				ISO:      req.ISO,
				Reseau:   req.Reseau,
				Notes:    req.Notes,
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
			updated, err := hyperv.UpdateVM(req.Ism, req.Mokh, req.DhakraMB, req.ISO, req.Reseau, req.Notes, req.SecureBoot)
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
			writeErr(w, http.StatusBadRequest, "El clonage rapide disponible lel VMs QEMU taw ; pour Hyper-V utilise Tsawer (Checkpoints).")
			return
		}
		cloned, err := vm.CloneVM(req.Source, req.Cible)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, cloned)
	})

	mux.HandleFunc("/api/vms/action", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "POST barka")
			return
		}
		cmd := r.URL.Query().Get("cmd")
		ism := r.URL.Query().Get("ism")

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
				err = fmt.Errorf("amr '%s' mouch ma3rouf", cmd)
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
				err = fmt.Errorf("amr '%s' mouch ma3rouf", cmd)
			}
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "mreiguel"})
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
			writeJSON(w, http.StatusOK, map[string]string{"status": "mreiguel"})
		default:
			writeErr(w, http.StatusMethodNotAllowed, "GET walla POST barka")
		}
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
			return fmt.Errorf("ma najamtech n7el port local: %w", lerr)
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
	url := fmt.Sprintf("http://127.0.0.1:%d", actualPort)
	httpSrv := &http.Server{Handler: mux}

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
			"TunBox Studio 2130 — Hyperviseur Tri-Moteur Portable",
			profileDir,
			icoBytes,
			func(fn func()) {
				closeMu.Lock()
				closeNativeFn = fn
				closeMu.Unlock()
			},
		)
		if ok {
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
		fmt.Println("   TunBox Studio v3.2 [DESKTOP PORTABLE 2130] — Tri-Engine        ")
		fmt.Println("   Hyper-V Natif (Type 1) · TunCore WHPX · QEMU Turbo (Option)    ")
		fmt.Println("==================================================================")
		fmt.Printf("[MREIGUEL] Interface 7adhra 3la : %s\n", url)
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
