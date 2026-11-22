package hyperv

import "time"

// Capability indique si le moteur natif Windows Hyper-V (Type 1) est prêt.
type Capability struct {
	Available       bool   `json:"available"`
	ServiceRunning  bool   `json:"service_running"`
	HasPermission   bool   `json:"has_permission"`
	DefaultSwitch   string `json:"default_switch"`
	Message         string `json:"message"`
	EnableHint      string `json:"enable_hint"`
	NeedsAdmin      bool   `json:"needs_admin"`
}

// Config stocke la configuration locale d'une VM gérée par le moteur natif Hyper-V.
type Config struct {
	Ism           string    `json:"ism"`
	Engine        string    `json:"engine"`          // toujours "hyperv"
	TypeOS        string    `json:"type_os"`         // "linux", "windows", "autre"
	Generation    int       `json:"generation"`      // 2 (UEFI) ou 1 (BIOS)
	SecureBoot    bool      `json:"secure_boot"`
	Mokh          int       `json:"mokh"`            // vCPU
	DhakraMB      int       `json:"dhakra_mb"`       // RAM Mo
	DisqueGB      int       `json:"disque_gb"`       // Taille VHDX Go
	DisquePath    string    `json:"disque_path"`     // Chemin disk.vhdx
	ISO           string    `json:"iso"`
	Reseau        string    `json:"reseau"`          // "nat" ou "aucun"
	SwitchName    string    `json:"switch_name"`
	Notes         string    `json:"notes"`
	CreeLe        time.Time `json:"cree_le"`
}

// Snapshot représente un point de contrôle (Checkpoint) Hyper-V.
type Snapshot struct {
	ID      string `json:"id"`
	Tag     string `json:"tag"`
	Taille  string `json:"taille"`
	Date    string `json:"date"`
	VMClock string `json:"vm_clock"`
}

// StatusView expose l'état et la télémétrie temps réel d'une VM Hyper-V.
type StatusView struct {
	Config
	Etat          string `json:"etat"`            // "Ye5dem", "M3alla9", "We9ef"
	EtatCode      string `json:"etat_code"`       // "running", "paused", "stopped"
	DisqueReel    string `json:"disque_reel"`
	CPUUsage      int    `json:"cpu_usage"`       // % CPU temps réel
	RAMAssignedMB int64  `json:"ram_assigned_mb"` // RAM réelle allouée en Mo
	Uptime        string `json:"uptime"`
}
