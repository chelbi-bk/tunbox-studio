// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package vm

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"tunbox/internal/native"
	"tunbox/internal/winapp"
)

func FindBinary(name string) (string, error) {
	candidates := []string{}
	binName := name
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(binName), ".exe") {
		binName += ".exe"
	}

	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		candidates = append(candidates,
			filepath.Join(exeDir, "qemu", binName),
			filepath.Join(exeDir, binName),
		)
	}

	if p, err := exec.LookPath(binName); err == nil {
		return p, nil
	}

	if runtime.GOOS == "windows" {
		candidates = append(candidates,
			filepath.Join(`C:\Program Files\qemu`, binName),
			filepath.Join(`C:\Program Files (x86)\qemu`, binName),
			filepath.Join(`C:\msys64\ucrt64\bin`, binName),
			filepath.Join(`C:\msys64\mingw64\bin`, binName),
		)
	} else if runtime.GOOS == "darwin" {
		candidates = append(candidates,
			filepath.Join("/opt/homebrew/bin", binName),
			filepath.Join("/usr/local/bin", binName),
		)
	} else {
		candidates = append(candidates,
			filepath.Join("/usr/bin", binName),
			filepath.Join("/usr/local/bin", binName),
		)
	}

	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c, nil
		}
	}

	return "", fmt.Errorf("ma l9itech '%s'. Installe QEMU (qemu.weilnetz.de/w64/) walla 7ot dossier 'qemu' ba7dha tunbox.exe", binName)
}


func runHiddenOutput(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	winapp.HideCommandWindow(cmd)
	return cmd.CombinedOutput()
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		return strings.TrimSpace(s[:idx])
	}
	return s
}

func defaultAccelString(nativeCap native.Capability) string {
	switch runtime.GOOS {
	case "windows":
		if nativeCap.Supported {
			return "whpx (Matériel rapide)"
		}
		return "tcg (Logiciel lent — WHPX désactivé !)"
	case "darwin":
		return "hvf (Matériel rapide)"
	default:
		return "kvm (Matériel rapide)"
	}
}

func RunDiagnostic() Diagnostic {
	nc := native.CheckCapability()
	d := Diagnostic{
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		CPUHote:     runtime.NumCPU(),
		DossierVMs:  BaseDir(),
		AccelDefaut: defaultAccelString(nc),
		NativeCap:   nc,
	}

	qemuPath, err1 := FindBinary("qemu-system-x86_64")
	if err1 == nil {
		d.QEMUPath = qemuPath
		if out, err := runHiddenOutput(qemuPath, "--version"); err == nil {
			d.QEMUVersion = firstLine(string(out))
		}
	}

	imgPath, err2 := FindBinary("qemu-img")
	if err2 == nil {
		d.QEMUImgPath = imgPath
		if out, err := runHiddenOutput(imgPath, "--version"); err == nil {
			d.QEMUImgVersion = firstLine(string(out))
		}
	}

	if err1 == nil && err2 == nil {
		d.Pret = true
		if runtime.GOOS == "windows" && !nc.Supported {
			d.Message = "QEMU mawjoud, ama WHPX (accélération matérielle) mouch activé ! Activi 'Plateforme d'hyperviseur Windows' bech el VMs ywalliw asra3 b 5x à 10x."
		} else {
			d.Message = "Koll chay mriguel ! Moteur Natif TunCore (WHPX) + Mode Turbo 7adhrin."
		}
	} else {
		d.Pret = false
		d.Message = "QEMU na9es lel OS complets (Zorin/Windows). Tnajem testa3mel Moteur Natif TunCore (WHPX) tawa bla QEMU, walla t'installi QEMU."
	}
	return d
}

func CreateVM(cfg Config) (Config, error) {
	cfg.Ism = strings.TrimSpace(cfg.Ism)
	if err := ValidateName(cfg.Ism); err != nil {
		return cfg, err
	}
	if _, err := LoadConfig(cfg.Ism); err == nil {
		return cfg, fmt.Errorf("famma VM okhra b nafs el ism '%s'", cfg.Ism)
	}

	if cfg.Mokh < 1 {
		cfg.Mokh = 2
	}
	if cfg.DhakraMB < 256 {
		cfg.DhakraMB = 2048
	}
	if cfg.DisqueGB < 1 {
		cfg.DisqueGB = 20
	}
	if cfg.TypeOS == "" {
		cfg.TypeOS = "linux"
	}
	if cfg.Affichage == "" {
		cfg.Affichage = "fenetre"
	}
	if cfg.CarteGraph == "" {
		if cfg.TypeOS == "linux" {
			cfg.CarteGraph = "virtio"
		} else {
			cfg.CarteGraph = "std"
		}
	}
	if cfg.Reseau == "" {
		cfg.Reseau = "nat"
	}
	if cfg.Accel == "" {
		cfg.Accel = "auto"
	}
	cfg.ISO = strings.Trim(strings.TrimSpace(cfg.ISO), "\"")
	cfg.Ports = strings.TrimSpace(cfg.Ports)
	cfg.DossierPartag = strings.Trim(strings.TrimSpace(cfg.DossierPartag), "\"")

	imgBin, err := FindBinary("qemu-img")
	if err != nil {
		return cfg, err
	}

	dir := VMDir(cfg.Ism)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return cfg, err
	}

	diskPath := filepath.Join(dir, "disk.qcow2")
	cmd := exec.Command(imgBin, "create", "-f", "qcow2", diskPath, fmt.Sprintf("%dG", cfg.DisqueGB))
	winapp.HideCommandWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.RemoveAll(dir)
		return cfg, fmt.Errorf("ma najjamtech nasna3 el disque QCOW2: %s", strings.TrimSpace(string(out)))
	}

	qmpPort, vncPort := NextPorts()
	cfg.DisquePath = diskPath
	cfg.PortQMP = qmpPort
	cfg.PortVNC = vncPort
	cfg.CreeLe = time.Now()

	if err := SaveConfig(cfg); err != nil {
		_ = os.RemoveAll(dir)
		return cfg, err
	}
	return cfg, nil
}

func UpdateVM(ism string, patch Config) (Config, error) {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return cfg, err
	}
	if _, code := QueryVMState(cfg.PortQMP); code != "stopped" {
		return cfg, fmt.Errorf("wa99ef el VM '%s' 9bal ma tbaddel el paramètres mte3ha", ism)
	}

	if patch.Mokh >= 1 {
		cfg.Mokh = patch.Mokh
	}
	if patch.DhakraMB >= 256 {
		cfg.DhakraMB = patch.DhakraMB
	}
	if patch.TypeOS != "" {
		cfg.TypeOS = patch.TypeOS
	}
	if patch.Affichage != "" {
		cfg.Affichage = patch.Affichage
	}
	if patch.CarteGraph != "" {
		cfg.CarteGraph = patch.CarteGraph
	}
	if patch.Reseau != "" {
		cfg.Reseau = patch.Reseau
	}
	cfg.MACAddress = strings.TrimSpace(patch.MACAddress)
	if patch.Accel != "" {
		cfg.Accel = patch.Accel
	}
	cfg.ModeTurbo = patch.ModeTurbo
	cfg.ISO = strings.Trim(strings.TrimSpace(patch.ISO), "\"")
	cfg.Ports = strings.TrimSpace(patch.Ports)
	cfg.DossierPartag = strings.Trim(strings.TrimSpace(patch.DossierPartag), "\"")
	cfg.Audio = patch.Audio
	cfg.Notes = patch.Notes

	if err := SaveConfig(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// EjectISO retire l'image ISO d'une VM arrêtée en 1 clic.
func EjectISO(ism string) (Config, error) {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return cfg, err
	}
	if _, code := QueryVMState(cfg.PortQMP); code != "stopped" {
		return cfg, fmt.Errorf("wa99ef el VM '%s' 9bal ma tna77i el ISO", ism)
	}
	cfg.ISO = ""
	if err := SaveConfig(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func ResizeDisk(ism string, extraGB int) (Config, error) {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return cfg, err
	}
	if extraGB < 1 {
		return cfg, fmt.Errorf("a3ti rakm Go akber men 0 bech tzid fil disque")
	}
	if _, code := QueryVMState(cfg.PortQMP); code != "stopped" {
		return cfg, fmt.Errorf("wa99ef el VM '%s' 9bal ma tkabber el disque", ism)
	}
	imgBin, err := FindBinary("qemu-img")
	if err != nil {
		return cfg, err
	}
	cmd := exec.Command(imgBin, "resize", cfg.DisquePath, fmt.Sprintf("+%dG", extraGB))
	winapp.HideCommandWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return cfg, fmt.Errorf("ma najjamtech nkabber el disque: %s", strings.TrimSpace(string(out)))
	}
	cfg.DisqueGB += extraGB
	_ = SaveConfig(cfg)
	return cfg, nil
}

func buildPortForwardArg(portsSpec string) string {
	if strings.TrimSpace(portsSpec) == "" {
		return ""
	}
	parts := strings.Split(portsSpec, ",")
	var fwds []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		kv := strings.Split(p, ":")
		if len(kv) != 2 {
			continue
		}
		hostPort, err1 := strconv.Atoi(strings.TrimSpace(kv[0]))
		guestPort, err2 := strconv.Atoi(strings.TrimSpace(kv[1]))
		if err1 == nil && err2 == nil && hostPort > 0 && guestPort > 0 {
			fwds = append(fwds, fmt.Sprintf("hostfwd=tcp::%d-:%d", hostPort, guestPort))
		}
	}
	if len(fwds) == 0 {
		return ""
	}
	return "," + strings.Join(fwds, ",")
}

// StartVM démarre une VM complète avec optimisations Turbo (WHPX/KVM/HVF, CPU max, cache writeback, VirtIO-VGA).
func StartVM(ism string, forceVNC bool) error {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return err
	}
	if _, code := QueryVMState(cfg.PortQMP); code != "stopped" {
		return fmt.Errorf("el VM '%s' déjà te5dem walla m3all9a", ism)
	}
	if cfg.ISO != "" {
		if _, err := os.Stat(cfg.ISO); err != nil {
			return fmt.Errorf("fichier ISO '%s' mouch mawjoud — thabbet fil chemin", cfg.ISO)
		}
	}

	qemuBin, err := FindBinary("qemu-system-x86_64")
	if err != nil {
		return err
	}

	machineType := "q35"
	if cfg.TypeOS == "autre" {
		machineType = "pc"
	}

	args := []string{
		"-name", fmt.Sprintf("TunBox v4.0 - %s", cfg.Ism),
		"-machine", fmt.Sprintf("type=%s", machineType),
	}

	// Accélération matérielle + profil CPU optimisé
	useHW := cfg.Accel != "tcg"
	switch runtime.GOOS {
	case "windows":
		if useHW && native.CheckCapability().Supported {
			// kernel-irqchip=off évite les blocages connus de WHPX sur certains PC Windows 10/11
			args = append(args, "-accel", "whpx,kernel-irqchip=off", "-cpu", "max")
		} else {
			args = append(args, "-accel", "tcg,thread=multi", "-cpu", "max")
		}
	case "darwin":
		if useHW {
			args = append(args, "-accel", "hvf", "-cpu", "host")
		} else {
			args = append(args, "-accel", "tcg,thread=multi", "-cpu", "max")
		}
	default:
		if useHW {
			args = append(args, "-accel", "kvm", "-cpu", "host")
		} else {
			args = append(args, "-accel", "tcg,thread=multi", "-cpu", "max")
		}
	}

	args = append(args,
		"-smp", fmt.Sprintf("cpus=%d,cores=%d,threads=1,sockets=1", cfg.Mokh, cfg.Mokh),
		"-m", strconv.Itoa(cfg.DhakraMB),
		"-usb",
		"-device", "usb-tablet",
		"-qmp", fmt.Sprintf("tcp:127.0.0.1:%d,server,nowait", cfg.PortQMP),
	)

	// Disque QCOW2 optimisé : cache=writeback + discard=unmap en Mode Turbo
	driveOpts := fmt.Sprintf("file=%s,format=qcow2", cfg.DisquePath)
	if cfg.TypeOS == "linux" {
		driveOpts += ",if=virtio"
	} else {
		driveOpts += ",if=ide"
	}
	if cfg.ModeTurbo {
		driveOpts += ",cache=writeback,discard=unmap,detect-zeroes=unmap"
	}
	args = append(args, "-drive", driveOpts)

	// CD-ROM ISO
	if cfg.ISO != "" {
		args = append(args, "-cdrom", cfg.ISO, "-boot", "order=dc,menu=on")
	} else {
		args = append(args, "-boot", "order=c,menu=on")
	}

	// Réseau (NAT, Host-Only, Interne VM-à-VM, ou Blech)
	nicModel := "e1000"
	if cfg.TypeOS == "linux" {
		nicModel = "virtio-net-pci"
	}
	macSuffix := ""
	if m := strings.TrimSpace(cfg.MACAddress); len(m) == 17 {
		macSuffix = ",mac=" + m
	}
	switch cfg.Reseau {
	case "aucun", "none", "blech":
		args = append(args, "-nic", "none")
	case "internal":
		args = append(args, "-netdev", "socket,id=net0,mcast=230.0.0.1:1234", "-device", nicModel+",netdev=net0"+macSuffix)
	case "hostonly":
		fwd := buildPortForwardArg(cfg.Ports)
		args = append(args, "-netdev", fmt.Sprintf("user,id=net0,restrict=on%s", fwd), "-device", nicModel+",netdev=net0"+macSuffix)
	default:
		fwd := buildPortForwardArg(cfg.Ports)
		args = append(args, "-netdev", fmt.Sprintf("user,id=net0%s", fwd), "-device", nicModel+",netdev=net0"+macSuffix)
	}

	// Dossier hôte partagé
	if cfg.DossierPartag != "" {
		if info, err := os.Stat(cfg.DossierPartag); err == nil && info.IsDir() {
			args = append(args, "-drive", fmt.Sprintf("file=fat:ro:%s,format=raw,media=disk", cfg.DossierPartag))
		}
	}

	// Audio
	if cfg.Audio {
		args = append(args, "-device", "intel-hda", "-device", "hda-duplex")
	}

	// Carte graphique & affichage
	vga := cfg.CarteGraph
	if vga == "" {
		if cfg.TypeOS == "linux" {
			vga = "virtio"
		} else {
			vga = "std"
		}
	}
	if forceVNC || cfg.Affichage == "vnc" || cfg.Affichage == "integre" {
		args = append(args, "-vga", vga, "-vnc", fmt.Sprintf("127.0.0.1:%d", cfg.PortVNC))
	} else {
		args = append(args, "-vga", vga)
	}

	logFile, err := os.OpenFile(LogPath(cfg.Ism), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("ma najjamtech n7el fichier log: %w", err)
	}
	_, _ = fmt.Fprintf(logFile, "=== TunBox v4.0 Session [%s] ===\nCMD: %s %s\n\n",
		time.Now().Format("2006-01-02 15:04:05"), qemuBin, strings.Join(args, " "))

	cmd := exec.Command(qemuBin, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile

	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("ma najjamtech n5addem QEMU: %w", err)
	}

	cfg.PID = cmd.Process.Pid
	_ = SaveConfig(cfg)

	go func() {
		errWait := cmd.Wait()
		if errWait != nil {
			_, _ = fmt.Fprintf(logFile, "\n[FIN] Processus QEMU w9ef b erreur: %v\n", errWait)
		} else {
			_, _ = fmt.Fprintf(logFile, "\n[FIN] Processus QEMU w9ef mriguel.\n")
		}
		_ = logFile.Close()
	}()

	return nil
}

func StopVM(ism string, force bool) error {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return err
	}
	if _, code := QueryVMState(cfg.PortQMP); code == "stopped" {
		return fmt.Errorf("el VM '%s' déjà we9fa", ism)
	}
	if force {
		_, err = QMPExecute(cfg.PortQMP, "quit")
		return err
	}
	_, err = QMPExecute(cfg.PortQMP, "system_powerdown")
	return err
}

func PauseVM(ism string) error {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return err
	}
	_, err = QMPExecute(cfg.PortQMP, "stop")
	return err
}

func ResumeVM(ism string) error {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return err
	}
	_, err = QMPExecute(cfg.PortQMP, "cont")
	return err
}

func RebootVM(ism string) error {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return err
	}
	_, err = QMPExecute(cfg.PortQMP, "system_reset")
	return err
}

func DeleteVM(ism string) error {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return err
	}
	if _, code := QueryVMState(cfg.PortQMP); code != "stopped" {
		return fmt.Errorf("wa99ef el VM '%s' 9bal ma tfassa5ha", ism)
	}
	return os.RemoveAll(VMDir(ism))
}

func CloneVM(srcIsm, dstIsm string) (Config, error) {
	var empty Config
	src, err := LoadConfig(srcIsm)
	if err != nil {
		return empty, err
	}
	if err := ValidateName(dstIsm); err != nil {
		return empty, err
	}
	if _, err := LoadConfig(dstIsm); err == nil {
		return empty, fmt.Errorf("famma VM okhra b ism '%s'", dstIsm)
	}
	if _, code := QueryVMState(src.PortQMP); code != "stopped" {
		return empty, fmt.Errorf("wa99ef el VM '%s' 9bal ma ta3mel copie (clonage)", srcIsm)
	}

	dstDir := VMDir(dstIsm)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return empty, err
	}

	dstDisk := filepath.Join(dstDir, "disk.qcow2")
	if err := copyFile(src.DisquePath, dstDisk); err != nil {
		_ = os.RemoveAll(dstDir)
		return empty, fmt.Errorf("ghalta wa9t el copie mta3 el disque: %w", err)
	}

	qmpPort, vncPort := NextPorts()
	dst := src
	dst.Ism = dstIsm
	dst.DisquePath = dstDisk
	dst.PortQMP = qmpPort
	dst.PortVNC = vncPort
	dst.PID = 0
	dst.CreeLe = time.Now()

	if err := SaveConfig(dst); err != nil {
		_ = os.RemoveAll(dstDir)
		return empty, err
	}
	return dst, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

func ListSnapshots(ism string) ([]Snapshot, error) {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return nil, err
	}
	imgBin, err := FindBinary("qemu-img")
	if err != nil {
		return nil, err
	}
	out, err := runHiddenOutput(imgBin, "snapshot", "-l", cfg.DisquePath)
	if err != nil {
		return nil, fmt.Errorf("ma najjamtech na9ra el snapshots: %s", strings.TrimSpace(string(out)))
	}

	var snaps []Snapshot
	lines := strings.Split(string(out), "\n")
	ws := regexp.MustCompile(`\s+`)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Snapshot list") || strings.HasPrefix(line, "ID") {
			continue
		}
		fields := ws.Split(line, -1)
		if len(fields) >= 6 {
			if len(fields) >= 7 && (fields[3] == "B" || fields[3] == "KiB" || fields[3] == "MiB" || fields[3] == "GiB") {
				snaps = append(snaps, Snapshot{
					ID: fields[0], Tag: fields[1], Taille: fields[2] + " " + fields[3],
					Date: fields[4] + " " + fields[5], VMClock: fields[6],
				})
			} else {
				snaps = append(snaps, Snapshot{
					ID: fields[0], Tag: fields[1], Taille: fields[2],
					Date: fields[3] + " " + fields[4], VMClock: fields[5],
				})
			}
		}
	}
	return snaps, nil
}

func CreateSnapshot(ism, snapName string) error {
	if err := ValidateName(snapName); err != nil {
		return fmt.Errorf("ism el taswira ghalet: %w", err)
	}
	cfg, err := LoadConfig(ism)
	if err != nil {
		return err
	}
	if _, code := QueryVMState(cfg.PortQMP); code != "stopped" {
		return fmt.Errorf("wa99ef el VM '%s' 9bal ma te5ou taswira (snapshot)", ism)
	}
	imgBin, err := FindBinary("qemu-img")
	if err != nil {
		return err
	}
	if out, err := runHiddenOutput(imgBin, "snapshot", "-c", snapName, cfg.DisquePath); err != nil {
		return fmt.Errorf("ghalta fil snapshot: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func RestoreSnapshot(ism, snapName string) error {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return err
	}
	if _, code := QueryVMState(cfg.PortQMP); code != "stopped" {
		return fmt.Errorf("wa99ef el VM '%s' 9bal ma trajja3 el taswira", ism)
	}
	imgBin, err := FindBinary("qemu-img")
	if err != nil {
		return err
	}
	if out, err := runHiddenOutput(imgBin, "snapshot", "-a", snapName, cfg.DisquePath); err != nil {
		return fmt.Errorf("ghalta fil rjou3 lel snapshot: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func DeleteSnapshot(ism, snapName string) error {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return err
	}
	if _, code := QueryVMState(cfg.PortQMP); code != "stopped" {
		return fmt.Errorf("wa99ef el VM '%s' 9bal ma tfassa5 el taswira", ism)
	}
	imgBin, err := FindBinary("qemu-img")
	if err != nil {
		return err
	}
	if out, err := runHiddenOutput(imgBin, "snapshot", "-d", snapName, cfg.DisquePath); err != nil {
		return fmt.Errorf("ghalta fi fas5 el snapshot: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func ReadLogs(ism string) (string, error) {
	if _, err := LoadConfig(ism); err != nil {
		return "", err
	}
	data, err := os.ReadFile(LogPath(ism))
	if err != nil {
		return "Ma famma 7atta log lel VM hedhi taw. 5addemha marra bech yodhhrou el logs.", nil
	}
	if len(data) > 16384 {
		data = data[len(data)-16384:]
	}
	return string(data), nil
}

func GetAllStatus() ([]StatusView, error) {
	configs, err := ListConfigs()
	if err != nil {
		return nil, err
	}
	result := make([]StatusView, 0, len(configs))
	for _, cfg := range configs {
		label, code := QueryVMState(cfg.PortQMP)
		diskReal := "0 o"
		if info, err := os.Stat(cfg.DisquePath); err == nil {
			diskReal = HumanSize(info.Size())
		}
		result = append(result, StatusView{
			Config:     cfg,
			Etat:       label,
			EtatCode:   code,
			DisqueReel: diskReal,
			VNCAdresse: fmt.Sprintf("127.0.0.1:%d", 5900+cfg.PortVNC),
		})
	}
	return result, nil
}
