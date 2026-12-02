// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package vm

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tunbox/internal/native"
	"tunbox/internal/portable"
)

// Config représente la configuration complète d'une machine virtuelle TunBox.
type Config struct {
	Ism           string    `json:"ism"`
	TypeOS        string    `json:"type_os"`         // "linux", "windows", "autre"
	Mokh          int       `json:"mokh"`            // Nombre de vCPU
	DhakraMB      int       `json:"dhakra_mb"`       // RAM en Mo
	DisqueGB      int       `json:"disque_gb"`       // Taille du disque QCOW2 en Go
	DisquePath    string    `json:"disque_path"`     // Chemin complet vers disk.qcow2
	ISO           string    `json:"iso"`             // Chemin vers le fichier .iso
	Affichage     string    `json:"affichage"`       // "fenetre" ou "vnc"
	CarteGraph    string    `json:"carte_graph"`     // "virtio", "std", "qxl"
	Reseau        string    `json:"reseau"`          // "nat", "hostonly", "internal", "aucun"
	MACAddress    string    `json:"mac_address"`     // Adresse MAC optionnelle
	Ports         string    `json:"ports"`           // Ex: "2222:22,8088:80"
	DossierPartag string    `json:"dossier_partage"` // Dossier hôte partagé (VVFAT)
	Accel         string    `json:"accel"`           // "auto" ou "tcg"
	ModeTurbo     bool      `json:"mode_turbo"`      // Cache writeback + CPU optimisé + VirtIO-GPU
	Audio         bool      `json:"audio"`
	PortVNC       int       `json:"port_vnc"`
	PortQMP       int       `json:"port_qmp"`
	PID           int       `json:"pid"`
	Notes         string    `json:"notes"`
	CreeLe        time.Time `json:"cree_le"`
}

// Snapshot représente un instantané QCOW2 d'une VM.
type Snapshot struct {
	ID      string `json:"id"`
	Tag     string `json:"tag"`
	Taille  string `json:"taille"`
	Date    string `json:"date"`
	VMClock string `json:"vm_clock"`
}

// StatusView regroupe la configuration et l'état temps réel d'une VM.
type StatusView struct {
	Config
	Etat       string `json:"etat"`        // "Te5dem", "M3all9a", "We9fa"
	EtatCode   string `json:"etat_code"`   // "running", "paused", "stopped"
	DisqueReel string `json:"disque_reel"` // Taille réelle occupée sur le disque hôte
	VNCAdresse string `json:"vnc_adresse"` // Ex: "127.0.0.1:5901"
}

// Diagnostic résume l'état complet de l'ordinateur hôte (moteur natif WHPX + backend OS complet).
type Diagnostic struct {
	OS             string            `json:"os"`
	Arch           string            `json:"arch"`
	CPUHote        int               `json:"cpu_hote"`
	QEMUPath       string            `json:"qemu_path"`
	QEMUVersion    string            `json:"qemu_version"`
	QEMUImgPath    string            `json:"qemu_img_path"`
	QEMUImgVersion string            `json:"qemu_img_version"`
	DossierVMs     string            `json:"dossier_vms"`
	AccelDefaut    string            `json:"accel_defaut"`
	NativeCap      native.Capability `json:"native_cap"`
	Pret           bool              `json:"pret"`
	Message        string            `json:"message"`
}

func BaseDir() string {
	return portable.SubDir("vms")
}

func VMDir(ism string) string {
	return portable.ResolveVMDir("vms", ism)
}

func LogPath(ism string) string {
	return filepath.Join(VMDir(ism), "qemu.log")
}

func ValidateName(ism string) error {
	ism = strings.TrimSpace(ism)
	if ism == "" {
		return fmt.Errorf("ism el VM ma ynajjamch ykoun feragh")
	}
	if len(ism) > 48 {
		return fmt.Errorf("ism el VM twil barcha (maximum 48 caractères)")
	}
	if strings.HasPrefix(ism, ".") || strings.Contains(ism, "..") {
		return fmt.Errorf("ism el VM ghalet (ma tabdech b no9ta)")
	}
	for _, r := range ism {
		isOK := (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '-' || r == '_'
		if !isOK {
			return fmt.Errorf("ism el VM fih caractère mamnou3 '%c' (esta3mel 7rouf, ar9am, '-' walla '_' kahaw)", r)
		}
	}
	return nil
}

func SaveConfig(cfg Config) error {
	dir := VMDir(cfg.Ism)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("ma najjamtech nasna3 el dossier %s: %w", dir, err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "config.json"), data, 0o644)
}

func LoadConfig(ism string) (Config, error) {
	var cfg Config
	if err := ValidateName(ism); err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(filepath.Join(VMDir(ism), "config.json"))
	if err != nil {
		return cfg, fmt.Errorf("el VM '%s' mouch mawjouda", ism)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("fichier config mta3 '%s' fased: %w", ism, err)
	}
	if cfg.Affichage == "" {
		cfg.Affichage = "integre"
	}
	if cfg.Reseau == "" {
		cfg.Reseau = "nat"
	}
	if cfg.TypeOS == "" {
		cfg.TypeOS = "linux"
	}
	if cfg.Accel == "" {
		cfg.Accel = "auto"
	}
	if cfg.CarteGraph == "" {
		if cfg.TypeOS == "linux" {
			cfg.CarteGraph = "std"
		} else {
			cfg.CarteGraph = "std"
		}
	}
	return cfg, nil
}

func ListConfigs() ([]Config, error) {
	if err := os.MkdirAll(BaseDir(), 0o755); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var list []Config
	for _, root := range portable.AllSubDirs("vms") {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			key := strings.ToLower(entry.Name())
			if seen[key] {
				continue
			}
			if cfg, err := LoadConfig(entry.Name()); err == nil {
				seen[key] = true
				list = append(list, cfg)
			}
		}
	}
	sort.Slice(list, func(i, j int) bool {
		return strings.ToLower(list[i].Ism) < strings.ToLower(list[j].Ism)
	})
	return list, nil
}

func NextPorts() (int, int) {
	vms, _ := ListConfigs()
	usedQMP := map[int]bool{}
	usedVNC := map[int]bool{}
	for _, v := range vms {
		usedQMP[v.PortQMP] = true
		usedVNC[v.PortVNC] = true
	}
	qmp := 4441
	for usedQMP[qmp] {
		qmp++
	}
	vnc := 1
	for usedVNC[vnc] {
		vnc++
	}
	return qmp, vnc
}

func HumanSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d o", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	suffixes := []string{"Ko", "Mo", "Go", "To"}
	if exp >= len(suffixes) {
		exp = len(suffixes) - 1
	}
	return fmt.Sprintf("%.1f %s", float64(bytes)/float64(div), suffixes[exp])
}
