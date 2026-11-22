# TunBox Studio v3.2 — Application Desktop Native, Portable & Admin (Tri-Moteur)

<p align="center">
  <img src="assets/tunbox-logo-2130.svg" width="150" alt="TunBox 2130 Logo"/>
</p>

<p align="center">
  <a href="https://github.com/chelbi-bk/tunbox-studio/releases/latest"><strong>⬇ Télécharger tunbox.exe (v3.2.0 Portable)</strong></a> ·
  <a href="#architecture-tri-moteur"><strong>⚡ Architecture Tri-Moteur</strong></a> ·
  <a href="#démarrage-rapide-windows-1011"><strong>🚀 Démarrage Rapide</strong></a>
</p>

---

**TunBox Studio v3.2** est une **véritable application Desktop Windows autonome, 100 % portable et lancée directement en Administrateur**, écrite en **Go pur (0 % CGO)** et en dialecte tunisien (Derja en caractères latins) :

- **🖥 Vraie fenêtre Desktop Win32 (0 % navigateur web, 0 % CMD)** : `tunbox.exe` crée sa propre fenêtre Windows native avec **WebView2 embarqué en mémoire** (barre de titre sombre Windows 11 via `DwmSetWindowAttribute`, logo 2130 dans la barre de titre et la barre des tâches, fermeture instantanée et propre). Aucun onglet Chrome/Edge/Vivaldi ne s'ouvre.
- **🛡 Lancement direct en Administrateur (UAC)** : manifeste Windows `requireAdministrator` + auto-élévation UAC en Go pur (`ShellExecuteW("runas")`). Un simple double-clic suffit pour piloter Hyper-V.
- **📦 100 % Portable (1 seul `.exe`, zéro DLL externe)** : aucun installateur requis. Les nouvelles données sont enregistrées dans `TunBox-Data\` à côté de `tunbox.exe`, tout en détectant automatiquement vos VMs existantes.

## Architecture Tri-Moteur

| Moteur | Technologie | Usage & Points Forts |
| :--- | :--- | :--- |
| **⚡ Hyper-V Natif (Par défaut)** | Windows Hyper-V Type 1 (`internal/hyperv/`) | Lance **Zorin OS, Windows 11, Ubuntu, Kali ou tout `.iso` sans QEMU**. Disques VHDX, UEFI (Gen 2) + Secure Boot auto, Checkpoints à chaud (*Tsawer*), télémétrie CPU/RAM/Uptime temps réel, éjection ISO en 1 clic et console `vmconnect.exe`. |
| **🧬 TunCore Silicium (Pur Go)** | `WinHvPlatform.dll` / WHPX (`internal/native/`) | Micro-hyperviseur bare-metal écrit de zéro (0 % QEMU) : chargeur Linux `bzImage` + `initramfs`, UART 8250, PIT 8254, xAPIC, CPIO et benchmark silicium validé à **1900.8 MIPS en 15.78 ms**. |
| **🔧 QEMU Turbo (En option)** | QEMU + QMP (`internal/vm/`) | Conservé en option pour les VMs `QCOW2`, contrôle QMP, redirections de ports NAT, dossiers partagés hôte et clonage rapide. |

## Démarrage Rapide (Windows 10/11)
1. Télécharge **`tunbox.exe`** depuis la section [Releases](https://github.com/chelbi-bk/tunbox-studio/releases/latest) *(ou compile avec `scripts\build_windows.bat`)*.
2. *(Pour Hyper-V Natif sous Windows 10/11 Pro / Enterprise)* Active Hyper-V une seule fois si nécessaire :
   ```powershell
   Enable-WindowsOptionalFeature -Online -FeatureName Microsoft-Hyper-V -All
   ```
3. **Double-clique directement sur `tunbox.exe`** et accepte la demande Administrateur (UAC) : la fenêtre Desktop native TunBox Studio s'ouvre immédiatement.

## Compilation depuis les sources
Prérequis : **Go 1.22+** sous Windows (`amd64`, aucun compilateur C/GCC requis).
```bat
scriptsuild_windows.bat
```
Le script récupère `go-webview2`, intègre l'icône 2130 (`assets\tunbox-2130.ico`) et le manifeste UAC (`assets\tunbox.manifest`), puis compile l'exécutable portable **`dist\tunbox.exe`**.

## Licence
Distribué sous licence **MIT** — voir le fichier [`LICENSE`](LICENSE).
