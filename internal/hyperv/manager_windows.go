//go:build windows

package hyperv

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"tunbox/internal/portable"
	"tunbox/internal/winapp"
)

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

	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", enc)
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
		c.Message = "Ma najamtech nthabet mel Hyper-V (" + fmt.Sprint(err) + ")."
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
		c.Message = "Moteur Natif Hyper-V mouch activé fil Windows. Activi Hyper-V (commande ci-dessous) w redemarri el PC — sinon asta3mel l'option QEMU."
	case !probe.Perm:
		c.Available = false
		c.NeedsAdmin = true
		c.Message = "Hyper-V mawjoud w ye5dem ! Ama lazem t7el tunbox.exe en tant qu'Administrateur (double-clique 3la scripts\\lancer_tunbox_admin.bat)."
	default:
		c.Available = true
		swInfo := "Sans switch"
		if probe.Sw != "" {
			swInfo = "Switch: " + probe.Sw
		}
		c.Message = fmt.Sprintf("MREIGUEL ! Moteur Natif Hyper-V (Type 1 · 0%% QEMU) 7adher (%s).", swInfo)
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
			return cfg, fmt.Errorf("fichier ISO '%s' mouch mawjoud — thabet fil chemin", cfg.ISO)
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

	swName := ""
	if cfg.Reseau != "aucun" {
		swName = capInfo.DefaultSwitch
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
	if swName != "" {
		fmt.Fprintf(&sb, "Connect-VMNetworkAdapter -VMName $name -SwitchName %s\n", psQuote(swName))
	} else {
		fmt.Fprintf(&sb, "Remove-VMNetworkAdapter -VMName $name -ErrorAction SilentlyContinue\n")
	}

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
		return fmt.Errorf("ma najamtech n7el vmconnect.exe: %v", err)
	}
	appendLog(ism, "Console native vmconnect.exe ouverte.")
	return nil
}

func StartVM(ism string) error {
	if _, err := LoadConfig(ism); err != nil {
		return err
	}
	if _, err := runPS(fmt.Sprintf("Start-VM -Name %s", psQuote(ism))); err != nil {
		return err
	}
	appendLog(ism, "VM démarrée sur le moteur natif Hyper-V (0% QEMU).")
	_ = OpenConsole(ism)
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
	appendLog(ism, "ISO éjectée + démarrage remis sur disque dur VHDX.")
	return cfg, nil
}

// UpdateVM met à jour CPU, RAM, ISO, Réseau et Notes d'une VM Hyper-V arrêtée.
func UpdateVM(ism string, mokh, dhakraMB int, iso, reseau, notes string, secureBoot bool) (Config, error) {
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

	var sb strings.Builder
	fmt.Fprintf(&sb, "$name = %s\n", psQuote(ism))
	fmt.Fprintf(&sb, "$vm = Get-VM -Name $name\n")
	fmt.Fprintf(&sb, "if ($vm.State -ne 'Off') { throw 'Wa9ef el VM 9bal ma tbaddel el paramètres.' }\n")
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
	if reseau != "" {
		cfg.Reseau = reseau
	}
	fmt.Fprintf(&sb, "Set-VM -VMName $name -Notes %s\n", psQuote(notes))

	if _, err := runPS(sb.String()); err != nil {
		return cfg, err
	}
	_ = SaveConfig(cfg)
	appendLog(ism, fmt.Sprintf("Paramètres mis à jour (%d vCPU, %d Mo RAM, ISO=%s).", cfg.Mokh, cfg.DhakraMB, cfg.ISO))
	return cfg, nil
}

func ResizeDisk(ism string, extraGB int) (Config, error) {
	cfg, err := LoadConfig(ism)
	if err != nil {
		return cfg, err
	}
	if extraGB < 1 {
		return cfg, fmt.Errorf("a3ti 3adad Go akber men 0")
	}
	newSize := cfg.DisqueGB + extraGB
	script := fmt.Sprintf(`
$vm = Get-VM -Name %s
if ($vm.State -ne 'Off') { throw 'Wa9ef el VM 9bal ma tkabber el disque.' }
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
  if ($vm.State -ne 'Off') { throw 'Wa9ef el VM 9bal ma tfassakhha.' }
  Remove-VM -Name %s -Force
}
`, psQuote(ism), psQuote(ism))
	if _, err := runPS(script); err != nil {
		return err
	}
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
		label, code := "We9ef", "stopped"
		var cpu int
		var ramMB int64
		uptime := "00:00:00"
		if st, ok := liveMap[strings.ToLower(cfg.Ism)]; ok {
			cpu = st.CPU
			ramMB = st.MemMB
			uptime = st.Uptime
			switch st.State {
			case "Running", "Starting":
				label, code = "Ye5dem", "running"
			case "Paused", "Saved", "Saving", "Pausing":
				label, code = "M3alla9", "paused"
			default:
				label, code = "We9ef", "stopped"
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
