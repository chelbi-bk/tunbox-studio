// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package share

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"tunbox/internal/portable"
	"tunbox/internal/winapp"
)

type SharedFile struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	SizeStr string `json:"size_str"`
	ModTime string `json:"mod_time"`
}

type Status struct {
	Enabled   bool     `json:"enabled"`
	Port      int      `json:"port"`
	PIN       string   `json:"pin"`
	Folder    string   `json:"folder"`
	URLs      []string `json:"urls"`
	PrimaryIP string   `json:"primary_ip"`
	FileCount int      `json:"file_count"`
}

var (
	mu      sync.Mutex
	enabled bool
	port    = 8790
	pin     string
	srv     *http.Server
	ln      net.Listener
)

func ShareDir() string {
	dir := portable.SubDir("TunShare")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func generatePIN() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	val := (uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2])) % 900000
	return fmt.Sprintf("%06d", 100000+val)
}

func humanBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d o", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %co", float64(b)/float64(div), "KMGTPE"[exp])
}

// detectHostIPs priorise l'adresse IP du vEthernet (Default Switch) Hyper-V puis le LAN local.
func detectHostIPs() (string, []string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1", []string{fmt.Sprintf("http://127.0.0.1:%d", port)}
	}
	var hvIPs []string
	var lanIPs []string

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		nameLow := strings.ToLower(iface.Name)
		isHV := strings.Contains(nameLow, "default switch") || strings.Contains(nameLow, "vethernet") || strings.Contains(nameLow, "hyper-v")
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLinkLocalUnicast() {
				continue
			}
			ipStr := ip4.String()
			if isHV {
				hvIPs = append(hvIPs, ipStr)
			} else {
				lanIPs = append(lanIPs, ipStr)
			}
		}
	}

	all := append(hvIPs, lanIPs...)
	if len(all) == 0 {
		all = []string{"127.0.0.1"}
	}
	urls := make([]string, 0, len(all))
	for _, ip := range all {
		urls = append(urls, fmt.Sprintf("http://%s:%d", ip, port))
	}
	return all[0], urls
}

func sanitizeFilename(name string) string {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	base = strings.TrimSpace(base)
	if base == "" || base == "." || base == ".." {
		return ""
	}
	return base
}

// ListFiles liste les fichiers disponibles dans le dossier partagé portable TunShare.
func ListFiles() ([]SharedFile, error) {
	dir := ShareDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []SharedFile
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, SharedFile{
			Name:    e.Name(),
			Size:    info.Size(),
			SizeStr: humanBytes(info.Size()),
			ModTime: info.ModTime().Format("2006-01-02 15:04"),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// SaveUpload enregistre un fichier dans le dossier TunShare.
func SaveUpload(filename string, r io.Reader) (string, error) {
	clean := sanitizeFilename(filename)
	if clean == "" {
		return "", fmt.Errorf("nom de fichier invalide")
	}
	dst := filepath.Join(ShareDir(), clean)
	f, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return "", err
	}
	return clean, nil
}

// DeleteFile supprime un fichier du dossier TunShare.
func DeleteFile(filename string) error {
	clean := sanitizeFilename(filename)
	if clean == "" {
		return fmt.Errorf("nom de fichier invalide")
	}
	return os.Remove(filepath.Join(ShareDir(), clean))
}

// FilePath retourne le chemin sécurisé d'un fichier TunShare.
func FilePath(filename string) (string, error) {
	clean := sanitizeFilename(filename)
	if clean == "" {
		return "", fmt.Errorf("nom de fichier invalide")
	}
	return filepath.Join(ShareDir(), clean), nil
}

func checkPIN(r *http.Request) bool {
	mu.Lock()
	cur := pin
	mu.Unlock()
	if cur == "" {
		return true
	}
	got := r.Header.Get("X-TunShare-Pin")
	if got == "" {
		got = r.URL.Query().Get("pin")
	}
	return got == cur
}

func buildGuestPortalMux() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, guestPortalHTML)
	})

	mux.HandleFunc("/api/files", func(w http.ResponseWriter, r *http.Request) {
		if !checkPIN(r) {
			http.Error(w, "PIN invalide", http.StatusUnauthorized)
			return
		}
		files, _ := ListFiles()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(files)
	})

	mux.HandleFunc("/api/upload", func(w http.ResponseWriter, r *http.Request) {
		if !checkPIN(r) {
			http.Error(w, "PIN invalide", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "POST uniquement", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseMultipartForm(512 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "fichier manquant", http.StatusBadRequest)
			return
		}
		defer f.Close()
		saved, err := SaveUpload(hdr.Filename, f)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"saved": saved})
	})

	mux.HandleFunc("/api/download", func(w http.ResponseWriter, r *http.Request) {
		if !checkPIN(r) {
			http.Error(w, "PIN invalide", http.StatusUnauthorized)
			return
		}
		p, err := FilePath(r.URL.Query().Get("name"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(p)))
		http.ServeFile(w, r, p)
	})

	mux.HandleFunc("/api/clipboard", func(w http.ResponseWriter, r *http.Request) {
		if !checkPIN(r) {
			http.Error(w, "PIN invalide", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			txt, _ := winapp.GetClipboardText()
			_ = json.NewEncoder(w).Encode(map[string]string{"text": txt})
			return
		}
		if r.Method == http.MethodPost {
			var req struct {
				Text string `json:"text"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "JSON invalide", http.StatusBadRequest)
				return
			}
			if err := winapp.SetClipboardText(req.Text); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
			return
		}
		http.Error(w, "GET ou POST", http.StatusMethodNotAllowed)
	})

	return mux
}

// GetStatus retourne l'état actuel du pont de partage TunShare.
func GetStatus() Status {
	mu.Lock()
	en := enabled
	p := port
	curPin := pin
	mu.Unlock()

	ip, urls := detectHostIPs()
	files, _ := ListFiles()
	return Status{
		Enabled:   en,
		Port:      p,
		PIN:       curPin,
		Folder:    ShareDir(),
		URLs:      urls,
		PrimaryIP: ip,
		FileCount: len(files),
	}
}

// SetEnabled active ou désactive le serveur local sécurisé par PIN TunShare.
func SetEnabled(want bool) (Status, error) {
	mu.Lock()
	defer mu.Unlock()

	if !want {
		if srv != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = srv.Shutdown(ctx)
			cancel()
			srv = nil
		}
		if ln != nil {
			_ = ln.Close()
			ln = nil
		}
		enabled = false
		ip, urls := detectHostIPs()
		files, _ := ListFiles()
		return Status{
			Enabled: false, Port: port, PIN: pin, Folder: ShareDir(),
			URLs: urls, PrimaryIP: ip, FileCount: len(files),
		}, nil
	}

	if enabled && srv != nil {
		ip, urls := detectHostIPs()
		files, _ := ListFiles()
		return Status{
			Enabled: true, Port: port, PIN: pin, Folder: ShareDir(),
			URLs: urls, PrimaryIP: ip, FileCount: len(files),
		}, nil
	}

	_ = ShareDir()
	var l net.Listener
	var err error
	for tryPort := 8790; tryPort < 8800; tryPort++ {
		l, err = net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", tryPort))
		if err == nil {
			port = tryPort
			break
		}
	}
	if l == nil {
		return Status{}, fmt.Errorf("impossible d'ouvrir le port TunShare (8790-8799): %w", err)
	}
	if pin == "" {
		pin = generatePIN()
	}

	s := &http.Server{Handler: buildGuestPortalMux()}
	ln = l
	srv = s
	enabled = true

	go func() {
		_ = s.Serve(l)
	}()

	ip, urls := detectHostIPs()
	files, _ := ListFiles()
	return Status{
		Enabled: true, Port: port, PIN: pin, Folder: ShareDir(),
		URLs: urls, PrimaryIP: ip, FileCount: len(files),
	}, nil
}

const guestPortalHTML = `<!DOCTYPE html>
<html lang="fr">
<head>
<meta charset="UTF-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>TunShare — Pont Fichiers & Presse-Papiers TunBox</title>
<style>
body{margin:0;font-family:system-ui,sans-serif;background:#040711;color:#f8fafc;padding:20px;max-width:780px;margin:auto}
h1{font-size:22px;margin:0 0 6px;color:#00e5ff} .sub{color:#94a3b8;font-size:13px;margin-bottom:18px}
.card{background:#0f172a;border:1px solid rgba(56,189,248,.25);border-radius:12px;padding:16px;margin-bottom:16px}
input,textarea{width:100%;box-sizing:border-box;background:#020617;color:#fff;border:1px solid #334155;border-radius:8px;padding:10px;font-size:14px}
button{background:linear-gradient(135deg,#ff2a6d,#be123c);color:#fff;border:none;border-radius:8px;padding:9px 14px;font-weight:700;cursor:pointer;margin-top:8px}
button.alt{background:#1e293b;border:1px solid rgba(56,189,248,.4);color:#67e8f9}
.row{display:flex;justify-content:space-between;align-items:center;padding:8px 0;border-bottom:1px solid rgba(255,255,255,.07)}
a{color:#00e5ff;text-decoration:none;font-weight:600}
</style>
</head>
<body>
<h1>📁 TunShare — Pont Hôte ↔ VM</h1>
<div class="sub">Échangez fichiers et presse-papiers entre cette VM et votre PC Windows sans rien installer.</div>
<div class="card">
  <strong>🔐 Code PIN TunBox (6 chiffres) :</strong>
  <div style="display:flex;gap:8px;margin-top:8px">
    <input id="pin" placeholder="Ex: 482910" maxlength="6" style="max-width:180px">
    <button onclick="unlock()">Connecter</button>
  </div>
</div>
<div id="app" style="display:none">
  <div class="card">
    <strong>📋 Presse-Papiers Bidirectionnel (Hôte Windows ↔ VM)</strong>
    <textarea id="clip" rows="3" style="margin-top:8px" placeholder="Texte synchronisé..."></textarea>
    <div style="display:flex;gap:8px;flex-wrap:wrap">
      <button class="alt" onclick="pullClip()">⬇ Récupérer du PC Windows</button>
      <button onclick="pushClip()">⬆ Envoyer vers le PC Windows</button>
    </div>
  </div>
  <div class="card">
    <strong>📤 Envoyer un fichier depuis cette VM vers Windows</strong>
    <input type="file" id="upfile" style="margin-top:8px">
    <button onclick="upload()">Envoyer vers TunShare</button>
  </div>
  <div class="card">
    <div style="display:flex;justify-content:space-between;align-items:center">
      <strong>📥 Fichiers disponibles dans TunShare</strong>
      <button class="alt" onclick="loadFiles()" style="margin:0">↻ Actualiser</button>
    </div>
    <div id="flist" style="margin-top:10px"></div>
  </div>
</div>
<script>
let PIN='';
async function unlock(){
  PIN=document.getElementById('pin').value.trim();
  const r=await fetch('/api/files',{headers:{'X-TunShare-Pin':PIN}});
  if(!r.ok){alert('PIN incorrect');return;}
  document.getElementById('app').style.display='block';
  loadFiles(); pullClip();
}
async function loadFiles(){
  const r=await fetch('/api/files',{headers:{'X-TunShare-Pin':PIN}});
  const files=await r.json();
  const el=document.getElementById('flist');
  if(!files||!files.length){el.innerHTML='<div class="sub">Aucun fichier pour le moment.</div>';return;}
  el.innerHTML=files.map(f=>'<div class="row"><span>'+f.name+' <small style="color:#94a3b8">('+f.size_str+')</small></span><a href="/api/download?name='+encodeURIComponent(f.name)+'&pin='+encodeURIComponent(PIN)+'">⬇ Télécharger</a></div>').join('');
}
async function upload(){
  const inp=document.getElementById('upfile'); if(!inp.files.length) return;
  const fd=new FormData(); fd.append('file',inp.files[0]);
  const r=await fetch('/api/upload',{method:'POST',headers:{'X-TunShare-Pin':PIN},body:fd});
  if(r.ok){inp.value='';loadFiles();alert('Fichier envoyé vers Windows !');} else alert('Erreur upload');
}
async function pullClip(){
  const r=await fetch('/api/clipboard',{headers:{'X-TunShare-Pin':PIN}});
  if(r.ok){const d=await r.json();document.getElementById('clip').value=d.text||'';}
}
async function pushClip(){
  const txt=document.getElementById('clip').value;
  const r=await fetch('/api/clipboard',{method:'POST',headers:{'X-TunShare-Pin':PIN,'Content-Type':'application/json'},body:JSON.stringify({text:txt})});
  if(r.ok) alert('Copié dans le presse-papiers de votre PC Windows !');
}
</script>
</body>
</html>`
