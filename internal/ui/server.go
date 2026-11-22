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
	"time"

	"tunbox/internal/vm"
)

//go:embed web/*
var webFS embed.FS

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

// Serve démarre le serveur web local TunBox Studio et ouvre le navigateur.
func Serve(port int, openUI bool) error {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(sub)))

	mux.HandleFunc("/api/diag", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, vm.RunDiagnostic())
	})

	mux.HandleFunc("/api/vms", func(w http.ResponseWriter, r *http.Request) {
		vms, err := vm.GetAllStatus()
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
		var cfg vm.Config
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeErr(w, http.StatusBadRequest, "Données ghaltin: "+err.Error())
			return
		}
		created, err := vm.CreateVM(cfg)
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
		var req vm.Config
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "Données ghaltin")
			return
		}
		updated, err := vm.UpdateVM(req.Ism, req)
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
		logs, err := vm.ReadLogs(ism)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"logs": logs})
	})

	var ln net.Listener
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

	url := fmt.Sprintf("http://127.0.0.1:%d", chosenPort)
	fmt.Println("====================================================")
	fmt.Println("   TunBox Studio v1.0 — Hyperviseur Tounsi Type 2   ")
	fmt.Println("====================================================")
	fmt.Printf("[MREIGUEL] Interface 7adhra 3la : %s\n", url)
	fmt.Println("[INFO] Khalli el fenetre hedhi m7alloula wa9t elli tekhdem b TunBox.")
	fmt.Println("[INFO] Enzel Ctrl+C bech tsakker el serveur.")

	if openUI {
		go func() {
			time.Sleep(350 * time.Millisecond)
			openBrowser(url)
		}()
	}

	return http.Serve(ln, mux)
}
