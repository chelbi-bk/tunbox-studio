//go:build windows

// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package hyperv

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"tunbox/internal/portable"
	"tunbox/internal/winapp"
)


var (
	capCacheMu   sync.Mutex
	capCacheVal  Capability
	capCacheAt   time.Time

	statCacheMu  sync.Mutex
	statCacheVal []StatusView
	statCacheAt  time.Time
)

func InvalidateCache() {
	statCacheMu.Lock()
	statCacheAt = time.Time{}
	statCacheMu.Unlock()
}

func BaseDir() string {
	return portable.SubDir("hyperv")
}

func VMDir(ism string) string {
	return portable.ResolveVMDir("hyperv", ism)
}

func LogPath(ism string) string {
	return filepath.Join(VMDir(ism), "hyperv.log")
}

func appendLog(ism, line string) {
	dir := VMDir(ism)
	_ = os.MkdirAll(dir, 0o755)
	f, err := os.OpenFile(LogPath(ism), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "[%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), line)
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// runPS exécute un script PowerShell encodé en UTF-16LE Base64 (zéro problème d'accents ou de guillemets).
func runPS(script string) (string, error) {
	full := "[Console]::OutputEncoding = [System.Text.Encoding]::UTF8\n$ProgressPreference = 'SilentlyContinue'\n$ErrorActionPreference = 'Stop'\n" + script
	runes := utf16.Encode([]rune(full))
	raw := make([]byte, len(runes)*2)
	for i, r := range runes {
		raw[i*2] = byte(r)
		raw[i*2+1] = byte(r >> 8)
	}
	enc := base64.StdEncoding.EncodeToString(raw)

	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-InputFormat", "None", "-ExecutionPolicy", "Bypass", "-EncodedCommand", enc)
	winapp.HideCommandWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	outStr := strings.TrimSpace(stdout.String())
	if err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = outStr
		}
		if errMsg == "" {
			errMsg = err.Error()
		}
		return outStr, fmt.Errorf("%s", compactPSError(errMsg))
	}
	return outStr, nil
}

func compactPSError(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "+") && !strings.HasPrefix(l, "At line:") && !strings.HasPrefix(l, "Au caractère") {
			if len(l) > 260 {
				return l[:260] + "..."
			}
			return l
		}
	}
	return strings.TrimSpace(s)
}

func humanSize(bytes int64) string {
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

// CheckCapability vérifie si Windows Hyper-V natif est installé, actif et accessible.
func CheckCapability() Capability {
	c := Capability{
		EnableHint: "Enable-WindowsOptionalFeature -Online -FeatureName Microsoft-Hyper-V -All",
	}

	script := `
$res = [ordered]@{
  hasCmd = [bool](Get-Command New-VM -ErrorAction SilentlyContinue)
  svc = $false
  perm = $false
  sw = ""
  err = ""
}
$s = Get-Service vmms -ErrorAction SilentlyContinue
if ($s -and $s.Status -eq 'Running') { $res.svc = $true }
if ($res.hasCmd -and $res.svc) {
  try {
    $null = Get-VM -ErrorAction Stop
    $res.perm = $true
    $dsw = Get-VMSwitch -Name "Default Switch" -ErrorAction SilentlyContinue
    if (-not $dsw) { $dsw = Get-VMSwitch -ErrorAction SilentlyContinue | Select-Object -First 1 }
    if ($dsw) { $res.sw = $dsw.Name }
  } catch {
    $res.err = $_.Exception.Message
  }
}
$res | ConvertTo-Json -Compress
`
	out, err := runPS(script)
	if err != nil || out == "" {
		c.Message = "Ma najjamtech nthabbet mel Hyper-V (" + fmt.Sprint(err) + ")."
		return c
	}

	var probe struct {
		HasCmd bool   `json:"hasCmd"`
		Svc    bool   `json:"svc"`
		Perm   bool   `json:"perm"`
		Sw     string `json:"sw"`
		Err    string `json:"err"`
	}
	if err := json.Unmarshal([]byte(out), &probe); err != nil {
		c.Message = "Natija Hyper-V ghalta."
		return c
	}

	c.ServiceRunning = probe.Svc
	c.HasPermission = probe.Perm
	c.DefaultSwitch = probe.Sw

	switch {
	case !probe.HasCmd || !probe.Svc:
		c.Available = false
		c.Message = "Moteur Natif Hyper-V mouch activé fil Windows. Activi Hyper-V (commande ci-dessous) w redemarri el PC — sinon esta3mel l'option QEMU."
	case !probe.Perm:
		c.Available = false
		c.NeedsAdmin = true
		c.Message = "Hyper-V mawjoud w ye5dem ! Ama lazem t7el tunbox.exe en tant qu'Administrateur (accepti el demande UAC wa9t t7el tunbox.exe)."
	default:
		c.Available = true
		swInfo := "Sans switch"
		if probe.Sw != "" {
			swInfo = "Switch: " + probe.Sw
		}
		c.Message = fmt.Sprintf("MRIGUEL ! Moteur Natif Hyper-V (Type 1 · 0%% QEMU) 7adher (%s).", swInfo)
	}
	return c
}

func Exists(ism string) bool {
	_, err := os.Stat(filepath.Join(VMDir(ism), "config.json"))
	return err == nil
}

func SaveConfig(cfg Config) error {
	dir := VMDir(cfg.Ism)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cfg.Engine = "hyperv"
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "config.json"), data, 0o644)
}

func LoadConfig(ism string) (Config, error) {
	var cfg Config
	data, err := os.ReadFile(filepath.Join(VMDir(ism), "config.json"))
	if err != nil {
		return cfg, fmt.Errorf("VM Hyper-V '%s' mouch mawjouda", ism)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	cfg.Engine = "hyperv"
	return cfg, nil
}

func ListConfigs() ([]Config, error) {
	if err := os.MkdirAll(BaseDir(), 0o755); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Config
	for _, root := range portable.AllSubDirs("hyperv") {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			key := strings.ToLower(e.Name())
			if seen[key] {
				continue
			}
			if cfg, err := LoadConfig(e.Name()); err == nil {
				seen[key] = true
				out = append(out, cfg)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Ism) < strings.ToLower(out[j].Ism)
	})
	return out, nil
}

// CreateVM crée une machine virtuelle native Hyper-V (VHDX dynamique, UEFI/BIOS, SecureBoot adapté à Zorin/Linux ou Windows, ISO bootable).
func CreateVM(cfg Config) (Config, error) {
	capInfo := CheckCapability()
	if !capInfo.Available {
		return cfg, fmt.Errorf("%s", capInfo.Message)
	}

	cfg.Ism = strings.TrimSpace(cfg.Ism)
	if cfg.Ism == "" {
		return cfg, fmt.Errorf("ism el VM feragh")
	}
	if Exists(cfg.Ism) {
		return cfg, fmt.Errorf("famma VM Hyper-V b nafs el ism '%s'", cfg.Ism)
	}
	if cfg.Mokh < 1 {
		cfg.Mokh = 2
	}
	if cfg.DhakraMB < 512 {
		cfg.DhakraMB = 4096
	}
	if cfg.DisqueGB < 4 {
		cfg.DisqueGB = 30
	}
	if cfg.TypeOS == "" {
		cfg.TypeOS = "linux"
	}
	if cfg.Reseau == "" {
		cfg.Reseau = "nat"
	}
	cfg.ISO = strings.Trim(strings.TrimSpace(cfg.ISO), "\"")
	if cfg.ISO != "" {
		if _, err := os.Stat(cfg.ISO); err != nil {
			return cfg, fmt.Errorf("fichier ISO '%s' mouch mawjoud — thabbet fil chemin", cfg.ISO)
		}
	}

	gen := 2
	secureBoot := false
	sbTemplate := "OpenSourceShieldedVM"
	switch cfg.TypeOS {
	case "windows":
		gen = 2
		secureBoot = true
		sbTemplate = "MicrosoftWindows"
	case "linux":
		gen = 2
		secureBoot = false // Indispensable pour Zorin OS / Ubuntu / Kali sans blocage signature
	default:
		gen = 1
		secureBoot = false
	}

	dir := VMDir(cfg.Ism)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return cfg, err
	}
	vhdxPath := filepath.Join(dir, "disk.vhdx")

	if cfg.Resolution == "" {
		cfg.Resolution = "1280x720"
	}
	swName, swErr := resolveOrCreateSwitch(cfg.Reseau, cfg.SwitchName, cfg.PhysAdapter)
	if swErr != nil {
		_ = os.RemoveAll(dir)
		return cfg, swErr
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "$name = %s\n", psQuote(cfg.Ism))
	fmt.Fprintf(&sb, "$vhdx = %s\n", psQuote(vhdxPath))
	fmt.Fprintf(&sb, "if (Get-VM -Name $name -ErrorAction SilentlyContinue) { throw 'Une VM Hyper-V porte déjà ce nom dans Windows.' }\n")
	fmt.Fprintf(&sb, "$vm = New-VM -Name $name -MemoryStartupBytes (%d * 1MB) -Generation %d -NewVHDPath $vhdx -NewVHDSizeBytes (%d * 1GB)\n",
		cfg.DhakraMB, gen, cfg.DisqueGB)
	fmt.Fprintf(&sb, "Set-VMProcessor -VMName $name -Count %d\n", cfg.Mokh)
	fmt.Fprintf(&sb, "Set-VMMemory -VMName $name -DynamicMemoryEnabled $false\n")
	fmt.Fprintf(&sb, "Set-VM -VMName $name -CheckpointType Standard -AutomaticStopAction ShutDown\n")
	if cfg.Notes != "" {
		fmt.Fprintf(&sb, "Set-VM -VMName $name -Notes %s\n", psQuote(cfg.Notes))
	}
	writeNetworkPS(&sb, swName, cfg.VLANID, cfg.MACAddress, cfg.MACSpoofing)
	rw, rh := parseResolution(cfg.Resolution)
	fmt.Fprintf(&sb, "try { Set-VMVideo -VMName $name -HorizontalResolution %d -VerticalResolution %d -ResolutionType Single -ErrorAction SilentlyContinue } catch {}\n", rw, rh)

	if gen == 2 {
		if secureBoot {
			fmt.Fprintf(&sb, "Set-VMFirmware -VMName $name -EnableSecureBoot On -SecureBootTemplate %s\n", psQuote(sbTemplate))
			fmt.Fprintf(&sb, "try { Set-VMKeyProtector -VMName $name -NewLocalKeyProtector; Enable-VMTPM -VMName $name } catch {}\n")
		} else {
			fmt.Fprintf(&sb, "Set-VMFirmware -VMName $name -EnableSecureBoot Off\n")
		}
		if cfg.ISO != "" {
			fmt.Fprintf(&sb, "$dvd = Add-VMDvdDrive -VMName $name -Path %s -Passthru\n", psQuote(cfg.ISO))
			fmt.Fprintf(&sb, "Set-VMFirmware -VMName $name -FirstBootDevice $dvd\n")
		} else {
			fmt.Fprintf(&sb, "Add-VMDvdDrive -VMName $name | Out-Null\n")
		}
	} else if cfg.ISO != "" {
		fmt.Fprintf(&sb, "Set-VMDvdDrive -VMName $name -Path %s\n", psQuote(cfg.ISO))
	}

	if _, err := runPS(sb.String()); err != nil {
		_ = os.RemoveAll(dir)
		return cfg, fmt.Errorf("Hyper-V CreateVM: %v", err)
	}

	cfg.Engine = "hyperv"
	cfg.Generation = gen
	cfg.SecureBoot = secureBoot
	cfg.DisquePath = vhdxPath
	cfg.SwitchName = swName
	cfg.CreeLe = time.Now()

	if err := SaveConfig(cfg); err != nil {
		return cfg, err
	}
	InvalidateCache()
	appendLog(cfg.Ism, fmt.Sprintf("VM Hyper-V créée (Gen%d, %d vCPU, %d Mo RAM, %d Go VHDX, ISO=%s)", gen, cfg.Mokh, cfg.DhakraMB, cfg.DisqueGB, cfg.ISO))
	return cfg, nil
}

// OpenConsole ouvre la fenêtre d'affichage native Hyper-V (vmconnect.exe) haute performance.
func OpenConsole(ism string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	vmc := `C:\Windows\System32\vmconnect.exe`
	if _, err := os.Stat(vmc); err != nil {
		vmc = "vmconnect.exe"
	}
	cmd := exec.Command(vmc, "localhost", ism)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ma najjamtech n7el vmconnect.exe: %v", err)
	}
	appendLog(ism, "Console native vmconnect.exe ouverte.")
	return nil
}

func StartVM(ism string) error {
	cfg, err := LoadConfig(ism)
	if err != nil {
		appendLog(ism, "[ERREUR Démarrage] Config introuvable: "+err.Error())
		return err
	}
	appendLog(ism, fmt.Sprintf("Demande de démarrage Hyper-V pour '%s' (RAM=%d Mo, vCPU=%d, Réseau=%s)...", cfg.Ism, cfg.DhakraMB, cfg.Mokh, cfg.Reseau))
	script := fmt.Sprintf(`
$vm = Get-VM -Name %s -ErrorAction Stop
if ($vm.State -ne 'Running') {
  Start-VM -VM $vm -ErrorAction Stop
}
`, psQuote(cfg.Ism))
	if _, err := runPS(script); err != nil {
		appendLog(ism, "[ERREUR Démarrage Hyper-V] "+err.Error())
		return err
	}
	InvalidateCache()
	appendLog(ism, "VM démarrée sur le moteur natif Hyper-V (0% QEMU) — affichage intégré dans TunBox.")
	return nil
}

func StopVM(ism string, force bool) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	var cmd string
	if force {
		cmd = fmt.Sprintf("Stop-VM -Name %s -TurnOff -Force", psQuote(ism))
	} else {
		cmd = fmt.Sprintf("Stop-VM -Name %s -Force", psQuote(ism))
	}
	if _, err := runPS(cmd); err != nil {
		return err
	}
	InvalidateCache()
	CloseInputWorker(ism)
	appendLog(ism, fmt.Sprintf("Arrêt demandé (force=%v).", force))
	return nil
}

func PauseVM(ism string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	if _, err := runPS(fmt.Sprintf("Suspend-VM -Name %s", psQuote(ism))); err != nil {
		return err
	}
	appendLog(ism, "VM mise en pause (Suspend-VM).")
	return nil
}

func ResumeVM(ism string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	if _, err := runPS(fmt.Sprintf("Resume-VM -Name %s", psQuote(ism))); err != nil {
		return err
	}
	appendLog(ism, "VM reprise (Resume-VM).")
	return nil
}

func RebootVM(ism string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	if _, err := runPS(fmt.Sprintf("Restart-VM -Name %s -Force", psQuote(ism))); err != nil {
		return err
	}
	appendLog(ism, "Redémarrage (Restart-VM).")
	return nil
}

// EjectISO retire le fichier ISO et remet le disque VHDX en premier périphérique de démarrage.
func EjectISO(ism string) (Config, error) {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return cfg, err
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "$name = %s\n", psQuote(ism))
	fmt.Fprintf(&sb, "Get-VMDvdDrive -VMName $name | Set-VMDvdDrive -Path $null\n")
	if cfg.Generation == 2 {
		fmt.Fprintf(&sb, "$hd = Get-VMHardDiskDrive -VMName $name | Select-Object -First 1\n")
		fmt.Fprintf(&sb, "if ($hd) { Set-VMFirmware -VMName $name -FirstBootDevice $hd }\n")
	}
	if _, err := runPS(sb.String()); err != nil {
		return cfg, err
	}
	cfg.ISO = ""
	_ = SaveConfig(cfg)
	InvalidateCache()
	appendLog(ism, "ISO éjectée + démarrage remis sur disque dur VHDX.")
	return cfg, nil
}

// UpdateVM met à jour CPU, RAM, ISO, Réseau complet (NAT/Bridged/Host-Only/Interne/Blech + VLAN + MAC), Résolution et Notes.
func UpdateVM(ism string, mokh, dhakraMB int, iso, reseau, switchName, physAdapter string, vlanID int, macAddr string, macSpoofing bool, resolution, notes string, secureBoot bool) (Config, error) {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return cfg, err
	}
	iso = strings.Trim(strings.TrimSpace(iso), "\"")
	if iso != "" {
		if _, err := os.Stat(iso); err != nil {
			return cfg, fmt.Errorf("fichier ISO '%s' mouch mawjoud", iso)
		}
	}
	if reseau == "" {
		reseau = cfg.Reseau
		if reseau == "" {
			reseau = "nat"
		}
	}
	if resolution == "" {
		resolution = cfg.Resolution
		if resolution == "" {
			resolution = "1280x720"
		}
	}

	swName, swErr := resolveOrCreateSwitch(reseau, switchName, physAdapter)
	if swErr != nil {
		return cfg, swErr
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "$name = %s\n", psQuote(ism))
	fmt.Fprintf(&sb, "$vm = Get-VM -Name $name\n")
	fmt.Fprintf(&sb, "if ($vm.State -ne 'Off') { throw 'Wa99ef el VM 9bal ma tbaddel el paramètres.' }\n")
	if mokh >= 1 {
		fmt.Fprintf(&sb, "Set-VMProcessor -VMName $name -Count %d\n", mokh)
		cfg.Mokh = mokh
	}
	if dhakraMB >= 512 {
		fmt.Fprintf(&sb, "Set-VMMemory -VMName $name -StartupBytes (%d * 1MB) -DynamicMemoryEnabled $false\n", dhakraMB)
		cfg.DhakraMB = dhakraMB
	}
	if cfg.Generation == 2 {
		if secureBoot {
			fmt.Fprintf(&sb, "Set-VMFirmware -VMName $name -EnableSecureBoot On\n")
		} else {
			fmt.Fprintf(&sb, "Set-VMFirmware -VMName $name -EnableSecureBoot Off\n")
		}
		cfg.SecureBoot = secureBoot
	}

	writeNetworkPS(&sb, swName, vlanID, macAddr, macSpoofing)
	rw, rh := parseResolution(resolution)
	fmt.Fprintf(&sb, "try { Set-VMVideo -VMName $name -HorizontalResolution %d -VerticalResolution %d -ResolutionType Single -ErrorAction SilentlyContinue } catch {}\n", rw, rh)

	if iso != "" {
		fmt.Fprintf(&sb, "$dvd = Get-VMDvdDrive -VMName $name | Select-Object -First 1\n")
		fmt.Fprintf(&sb, "if (-not $dvd) { $dvd = Add-VMDvdDrive -VMName $name -Path %s -Passthru } else { Set-VMDvdDrive -VMName $name -Path %s }\n", psQuote(iso), psQuote(iso))
		if cfg.Generation == 2 {
			fmt.Fprintf(&sb, "$dvd = Get-VMDvdDrive -VMName $name | Select-Object -First 1\n")
			fmt.Fprintf(&sb, "Set-VMFirmware -VMName $name -FirstBootDevice $dvd\n")
		}
	} else {
		fmt.Fprintf(&sb, "Get-VMDvdDrive -VMName $name | Set-VMDvdDrive -Path $null\n")
		if cfg.Generation == 2 {
			fmt.Fprintf(&sb, "$hd = Get-VMHardDiskDrive -VMName $name | Select-Object -First 1\n")
			fmt.Fprintf(&sb, "if ($hd) { Set-VMFirmware -VMName $name -FirstBootDevice $hd }\n")
		}
	}

	cfg.ISO = iso
	cfg.Notes = notes
	cfg.Reseau = reseau
	cfg.SwitchName = swName
	cfg.PhysAdapter = physAdapter
	cfg.VLANID = vlanID
	cfg.MACAddress = cleanMAC(macAddr)
	cfg.MACSpoofing = macSpoofing
	cfg.Resolution = resolution
	cfg.SandboxMode = (reseau == "aucun")

	fmt.Fprintf(&sb, "Set-VM -VMName $name -Notes %s\n", psQuote(notes))

	if _, err := runPS(sb.String()); err != nil {
		return cfg, err
	}
	_ = SaveConfig(cfg)
	InvalidateCache()
	appendLog(ism, fmt.Sprintf("Paramètres mis à jour (%d vCPU, %d Mo, Réseau=%s/%s, VLAN=%d, Résolution=%s).", cfg.Mokh, cfg.DhakraMB, cfg.Reseau, cfg.SwitchName, cfg.VLANID, cfg.Resolution))
	return cfg, nil
}

func ResizeDisk(ism string, extraGB int) (Config, error) {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return cfg, err
	}
	if extraGB < 1 {
		return cfg, fmt.Errorf("a3ti rakm Go akber men 0")
	}
	newSize := cfg.DisqueGB + extraGB
	script := fmt.Sprintf(`
$vm = Get-VM -Name %s
if ($vm.State -ne 'Off') { throw 'Wa99ef el VM 9bal ma tkabber el disque.' }
Resize-VHD -Path %s -SizeBytes (%d * 1GB)
`, psQuote(ism), psQuote(cfg.DisquePath), newSize)
	if _, err := runPS(script); err != nil {
		return cfg, err
	}
	cfg.DisqueGB = newSize
	_ = SaveConfig(cfg)
	appendLog(ism, fmt.Sprintf("Disque VHDX agrandi à %d Go.", newSize))
	return cfg, nil
}

func DeleteVM(ism string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	script := fmt.Sprintf(`
$vm = Get-VM -Name %s -ErrorAction SilentlyContinue
if ($vm) {
  if ($vm.State -ne 'Off') { throw 'Wa99ef el VM 9bal ma tfassa5ha.' }
  Remove-VM -Name %s -Force
}
`, psQuote(ism), psQuote(ism))
	if _, err := runPS(script); err != nil {
		return err
	}
	InvalidateCache()
	return os.RemoveAll(VMDir(ism))
}

func ListSnapshots(ism string) ([]Snapshot, error) {
	if _, err := LoadConfig(ism); err != nil {
		return nil, err
	}
	script := fmt.Sprintf(`
$snaps = @(Get-VMSnapshot -VMName %s -ErrorAction SilentlyContinue | ForEach-Object {
  [ordered]@{
    id = $_.Id.ToString().Substring(0,8)
    tag = $_.Name
    taille = $_.SnapshotType.ToString()
    date = $_.CreationTime.ToString("yyyy-MM-dd HH:mm")
    vm_clock = "Hyper-V"
  }
})
ConvertTo-Json -InputObject $snaps -Compress
`, psQuote(ism))
	out, err := runPS(script)
	if err != nil {
		return nil, err
	}
	if out == "" || out == "null" {
		return []Snapshot{}, nil
	}
	var snaps []Snapshot
	if err := json.Unmarshal([]byte(out), &snaps); err != nil {
		return []Snapshot{}, nil
	}
	return snaps, nil
}

func CreateSnapshot(ism, tag string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	if strings.TrimSpace(tag) == "" {
		return fmt.Errorf("a3ti ism lel taswira")
	}
	if _, err := runPS(fmt.Sprintf("Checkpoint-VM -Name %s -SnapshotName %s", psQuote(ism), psQuote(tag))); err != nil {
		return err
	}
	appendLog(ism, "Checkpoint créé: "+tag)
	return nil
}

func RestoreSnapshot(ism, tag string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	if _, err := runPS(fmt.Sprintf("Restore-VMSnapshot -VMName %s -Name %s -Confirm:$false", psQuote(ism), psQuote(tag))); err != nil {
		return err
	}
	appendLog(ism, "Checkpoint restauré: "+tag)
	return nil
}

func DeleteSnapshot(ism, tag string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	if _, err := runPS(fmt.Sprintf("Remove-VMSnapshot -VMName %s -Name %s -Confirm:$false", psQuote(ism), psQuote(tag))); err != nil {
		return err
	}
	appendLog(ism, "Checkpoint supprimé: "+tag)
	return nil
}

func ReadLogs(ism string) (string, error) {
	if _, err := LoadConfig(ism); err != nil {
		return "", err
	}
	data, err := os.ReadFile(LogPath(ism))
	if err != nil {
		return "Journal Hyper-V prêt. Aucune action enregistrée pour le moment.", nil
	}
	return string(data), nil
}

type hvLiveItem struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	CPU    int    `json:"cpu"`
	MemMB  int64  `json:"mem_mb"`
	Uptime string `json:"uptime"`
}

// GetAllStatus récupère toutes les VMs Hyper-V gérées par TunBox avec leur télémétrie temps réel.
func GetAllStatus() ([]StatusView, error) {
	statCacheMu.Lock()
	if !statCacheAt.IsZero() && time.Since(statCacheAt) < 1500*time.Millisecond {
		cp := make([]StatusView, len(statCacheVal))
		copy(cp, statCacheVal)
		statCacheMu.Unlock()
		return cp, nil
	}
	statCacheMu.Unlock()
	out, err := getAllStatusUncached()
	if err == nil {
		statCacheMu.Lock()
		statCacheVal = out
		statCacheAt = time.Now()
		statCacheMu.Unlock()
	}
	return out, err
}

func getAllStatusUncached() ([]StatusView, error) {
	configs, err := ListConfigs()
	if err != nil || len(configs) == 0 {
		return []StatusView{}, err
	}

	liveMap := map[string]hvLiveItem{}
	script := `
$list = @(Get-VM -ErrorAction SilentlyContinue | ForEach-Object {
  [ordered]@{
    name = $_.Name
    state = $_.State.ToString()
    cpu = [int]$_.CPUUsage
    mem_mb = [int64]($_.MemoryAssigned / 1MB)
    uptime = ("{0:00}:{1:00}:{2:00}" -f [int]$_.Uptime.TotalHours, $_.Uptime.Minutes, $_.Uptime.Seconds)
  }
})
ConvertTo-Json -InputObject $list -Compress
`
	if out, err := runPS(script); err == nil && out != "" && out != "null" {
		var items []hvLiveItem
		if json.Unmarshal([]byte(out), &items) == nil {
			for _, it := range items {
				liveMap[strings.ToLower(it.Name)] = it
			}
		}
	}

	result := make([]StatusView, 0, len(configs))
	for _, cfg := range configs {
		label, code := "We9fa", "stopped"
		var cpu int
		var ramMB int64
		uptime := "00:00:00"
		if st, ok := liveMap[strings.ToLower(cfg.Ism)]; ok {
			cpu = st.CPU
			ramMB = st.MemMB
			uptime = st.Uptime
			switch st.State {
			case "Running", "Starting":
				label, code = "Te5dem", "running"
			case "Paused", "Saved", "Saving", "Pausing":
				label, code = "M3all9a", "paused"
			default:
				label, code = "We9fa", "stopped"
			}
		}
		diskReal := "0 o"
		if info, err := os.Stat(cfg.DisquePath); err == nil {
			diskReal = humanSize(info.Size())
		}
		result = append(result, StatusView{
			Config:        cfg,
			Etat:          label,
			EtatCode:      code,
			DisqueReel:    diskReal,
			CPUUsage:      cpu,
			RAMAssignedMB: ramMB,
			Uptime:        uptime,
		})
	}
	return result, nil
}


func copyFileFast(src, dst string) error {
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
	buf := make([]byte, 4*1024*1024)
	if _, err := io.CopyBuffer(out, in, buf); err != nil {
		return err
	}
	return out.Sync()
}

// CloneVM duplique une VM Hyper-V (copie VHDX + nouvelle VM Hyper-V indépendante).
func CloneVM(srcIsm, dstIsm string) (Config, error) {
	src, err := LoadConfig(srcIsm)
	if err != nil {
		return Config{}, err
	}
	dstIsm = strings.TrimSpace(dstIsm)
	if dstIsm == "" {
		return Config{}, fmt.Errorf("a3tini ism el copie el jdida")
	}
	if Exists(dstIsm) {
		return Config{}, fmt.Errorf("el VM '%s' mawjouda deja", dstIsm)
	}
	if _, err := os.Stat(src.DisquePath); err != nil {
		return Config{}, fmt.Errorf("disque source introuvable: %s", src.DisquePath)
	}

	dstDir := filepath.Join(BaseDir(), dstIsm)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return Config{}, err
	}
	dstDisk := filepath.Join(dstDir, "disk.vhdx")
	if err := copyFileFast(src.DisquePath, dstDisk); err != nil {
		_ = os.RemoveAll(dstDir)
		return Config{}, fmt.Errorf("copie VHDX échouée (arrête d'abord la VM source): %w", err)
	}

	dst := src
	dst.Ism = dstIsm
	dst.DisquePath = dstDisk
	dst.CreeLe = time.Now()

	capInfo := CheckCapability()
	sw := dst.SwitchName
	if dst.Reseau != "aucun" && sw == "" {
		sw = capInfo.DefaultSwitch
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("$n=%s; $d=%s; $ram=[int64](%d)*1MB;\n", psQuote(dst.Ism), psQuote(dstDisk), dst.DhakraMB))
	sb.WriteString(fmt.Sprintf("New-VM -Name $n -MemoryStartupBytes $ram -Generation %d -VHDPath $d | Out-Null;\n", dst.Generation))
	sb.WriteString(fmt.Sprintf("Set-VMProcessor -VMName $n -Count %d;\n", dst.Mokh))
	sb.WriteString("Set-VMMemory -VMName $n -DynamicMemoryEnabled $false;\n")
	sb.WriteString("Set-VM -VMName $n -AutomaticCheckpointsEnabled $false -CheckpointType Standard;\n")
	if dst.Generation == 2 {
		if dst.SecureBoot {
			sb.WriteString("Set-VMFirmware -VMName $n -EnableSecureBoot On;\n")
		} else {
			sb.WriteString("Set-VMFirmware -VMName $n -EnableSecureBoot Off;\n")
		}
	}
	if dst.Reseau == "aucun" || sw == "" {
		sb.WriteString("Get-VMNetworkAdapter -VMName $n | Disconnect-VMNetworkAdapter -ErrorAction SilentlyContinue;\n")
	} else {
		sb.WriteString(fmt.Sprintf("Get-VMNetworkAdapter -VMName $n | Connect-VMNetworkAdapter -SwitchName %s -ErrorAction SilentlyContinue;\n", psQuote(sw)))
	}
	if _, err := runPS(sb.String()); err != nil {
		_ = os.RemoveAll(dstDir)
		return Config{}, fmt.Errorf("création clone Hyper-V échouée: %w", err)
	}

	if err := SaveConfig(dst); err != nil {
		return Config{}, err
	}
	InvalidateCache()
	appendLog(dst.Ism, fmt.Sprintf("Clone créé depuis '%s' (%d vCPU, %d Mo).", src.Ism, dst.Mokh, dst.DhakraMB))
	return dst, nil
}

// CompactDisk compresse le disque dynamique VHDX (la VM doit être arrêtée) pour libérer l'espace disque hôte.
func CompactDisk(ism string) (string, error) {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return "", err
	}
	var before int64
	if fi, err := os.Stat(cfg.DisquePath); err == nil {
		before = fi.Size()
	}
	script := fmt.Sprintf(`
$p = %s
$vm = Get-VM -Name %s -ErrorAction Stop
if ($vm.State -ne 'Off') { throw "Wa99ef el VM 9bal ma tcompacti el disque." }
try {
  Mount-VHD -Path $p -ReadOnly -ErrorAction Stop
  Optimize-VHD -Path $p -Mode Full -ErrorAction Stop
  Dismount-VHD -Path $p -ErrorAction SilentlyContinue
} catch {
  Dismount-VHD -Path $p -ErrorAction SilentlyContinue
  Optimize-VHD -Path $p -Mode Quick -ErrorAction Stop
}
`, psQuote(cfg.DisquePath), psQuote(ism))
	if _, err := runPS(script); err != nil {
		return "", err
	}
	var after int64
	if fi, err := os.Stat(cfg.DisquePath); err == nil {
		after = fi.Size()
	}
	InvalidateCache()
	msg := fmt.Sprintf("Disque compacté : %s -> %s", humanSize(before), humanSize(after))
	appendLog(ism, msg)
	return msg, nil
}

// SetNetworkIsolation active ou coupe instantanément le réseau (Mode Sandbox Isolé / Internet Default Switch).
func SetNetworkIsolation(ism string, isolated bool) (Config, error) {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return cfg, err
	}
	if isolated {
		if _, err := runPS(fmt.Sprintf("Get-VMNetworkAdapter -VMName %s | Disconnect-VMNetworkAdapter -ErrorAction Stop", psQuote(ism))); err != nil {
			return cfg, err
		}
		cfg.Reseau = "aucun"
		cfg.SandboxMode = true
		appendLog(ism, "🛡 Mode Sandbox Isolé activé : réseau totalement déconnecté.")
	} else {
		sw := cfg.SwitchName
		if sw == "" {
			sw = CheckCapability().DefaultSwitch
		}
		if sw == "" {
			sw = "Default Switch"
		}
		if _, err := runPS(fmt.Sprintf("Get-VMNetworkAdapter -VMName %s | Connect-VMNetworkAdapter -SwitchName %s -ErrorAction Stop", psQuote(ism), psQuote(sw))); err != nil {
			return cfg, err
		}
		cfg.Reseau = "nat"
		cfg.SwitchName = sw
		cfg.SandboxMode = false
		appendLog(ism, fmt.Sprintf("🌐 Réseau rétabli sur %s.", sw))
	}
	_ = SaveConfig(cfg)
	InvalidateCache()
	return cfg, nil
}

// SetNestedVirtualization active/désactive la virtualisation imbriquée (pour Docker / KVM dans la VM).
func SetNestedVirtualization(ism string, enabled bool) (Config, error) {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return cfg, err
	}
	val := "$false"
	if enabled {
		val = "$true"
	}
	script := fmt.Sprintf(`
$vm = Get-VM -Name %s -ErrorAction Stop
if ($vm.State -ne 'Off') { throw "Wa99ef el VM 9bal ma tbaddel el virtualisation imbriquée." }
Set-VMProcessor -VMName %s -ExposeVirtualizationExtensions %s -ErrorAction Stop
`, psQuote(ism), psQuote(ism), val)
	if _, err := runPS(script); err != nil {
		return cfg, err
	}
	cfg.NestedVirt = enabled
	_ = SaveConfig(cfg)
	InvalidateCache()
	appendLog(ism, fmt.Sprintf("Virtualisation imbriquée (Nested) : %v", enabled))
	return cfg, nil
}

// SandboxSnapshot crée ou met à jour le point de contrôle propre "Sandbox_Clean".
func SandboxSnapshot(ism string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	script := fmt.Sprintf(`
$old = Get-VMSnapshot -VMName %s -Name 'Sandbox_Clean' -ErrorAction SilentlyContinue
if ($null -ne $old) { Remove-VMSnapshot -VMSnapshot $old -ErrorAction SilentlyContinue }
Checkpoint-VM -Name %s -SnapshotName 'Sandbox_Clean' -ErrorAction Stop
`, psQuote(ism), psQuote(ism))
	if _, err := runPS(script); err != nil {
		return err
	}
	InvalidateCache()
	appendLog(ism, "🛡 Point propre 'Sandbox_Clean' sauvegardé.")
	return nil
}

// ResetSandbox restaure instantanément le point propre "Sandbox_Clean" en 1 clic.
func ResetSandbox(ism string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	script := fmt.Sprintf(`
$s = Get-VMSnapshot -VMName %s -Name 'Sandbox_Clean' -ErrorAction SilentlyContinue | Select-Object -Last 1
if ($null -eq $s) { throw "Aucun point propre 'Sandbox_Clean' trouvé. Clique d'abord sur 'Sauver Point Propre'." }
Restore-VMSnapshot -VMSnapshot $s -Confirm:$false -ErrorAction Stop
`, psQuote(ism))
	if _, err := runPS(script); err != nil {
		return err
	}
	InvalidateCache()
	appendLog(ism, "🧹 Sandbox réinitialisée vers 'Sandbox_Clean' !")
	return nil
}

// EnableEnhancedSession active le mode Session Avancée (HvSocket) pour audio & presse-papiers RDP dans vmconnect.
func EnableEnhancedSession(ism string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	script := fmt.Sprintf(`
Set-VMHost -EnableEnhancedSessionMode $true -ErrorAction SilentlyContinue
Set-VM -VMName %s -EnhancedSessionTransportType HvSocket -ErrorAction Stop
`, psQuote(ism))
	if _, err := runPS(script); err != nil {
		return err
	}
	appendLog(ism, "Mode Session Avancée (HvSocket · Audio & RDP) activé.")
	return nil
}

// GetGuestIPs retourne les adresses IPv4 signalées par Hyper-V Integration Services pour la VM.
func GetGuestIPs(ism string) ([]string, error) {
	script := fmt.Sprintf(`
$vm = Get-VM -Name %s -ErrorAction Stop
$ips = @()
foreach ($nic in $vm.NetworkAdapters) {
  foreach ($ip in $nic.IPAddresses) {
    if ($ip -match '^\d+\.\d+\.\d+\.\d+$' -and $ip -notlike '169.254.*') {
      $ips += $ip
    }
  }
}
ConvertTo-Json -InputObject @($ips) -Compress
`, psQuote(ism))
	out, err := runPS(script)
	if err != nil {
		return nil, err
	}
	if out == "" || out == "null" {
		return []string{}, nil
	}
	var ips []string
	_ = json.Unmarshal([]byte(out), &ips)
	return ips, nil
}
