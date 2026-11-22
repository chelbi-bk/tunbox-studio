# TunBox Studio v3.0 — Édition 2130 (Hyperviseur Tounsi Tri-Moteur)

<p align="center">
  <img src="assets/tunbox-logo-2130.svg" width="150" alt="TunBox 2130 Logo"/>
</p>

<p align="center">
  <a href="https://chelbi-bk.github.io/tunbox-studio/"><strong>🌐 Démo Web Interactive (GitHub Pages)</strong></a> ·
  <a href="https://github.com/chelbi-bk/tunbox-studio/releases/latest"><strong>⬇ Télécharger tunbox.exe (v3.0.0)</strong></a> ·
  <a href="#architecture-tri-moteur"><strong>⚡ Architecture Tri-Moteur</strong></a>
</p>

---

**TunBox Studio v3.0 (Édition 2130)** est un hyperviseur open source en dialecte tunisien (Derja en caractères latins), écrit en **Go pur**, qui combine **trois moteurs de virtualisation** dans un cockpit futuriste pensé pour 2130.

## Architecture Tri-Moteur

| Moteur | Technologie | Usage & Points Forts |
| :--- | :--- | :--- |
| **⚡ Hyper-V Natif (Par défaut)** | Windows Hyper-V Type 1 (`internal/hyperv/`) | Lance **Zorin OS, Windows 11, Ubuntu ou tout `.iso` sans QEMU**. Disques VHDX, UEFI + Secure Boot auto, Checkpoints à chaud, télémétrie CPU/RAM temps réel, console `vmconnect.exe`. |
| **🧬 TunCore Silicium (Pur Go)** | `WinHvPlatform.dll` / WHPX (`internal/native/`) | Micro-hyperviseur bare-metal écrit de zéro (0 % QEMU) : chargeur Linux `bzImage` + `initramfs`, UART 8250, PIT 8254, benchmark silicium validé à **1900.8 MIPS en 15.78 ms**. |
| **🔧 QEMU Turbo (En option)** | QEMU + QMP (`internal/vm/`) | Conservé en option pour les VMs `QCOW2`, redirections de ports, dossiers partagés et clonage rapide. |

## Évolution du Projet
- **v1.0.0** — Première version publique en Derja (moteur QEMU + QMP + QCOW2 + installation réussie de Zorin OS Éducation).
- **v2.0.0** — Création du moteur natif **TunCore WHPX** (0 % QEMU) validé à **1900.8 MIPS** sur processeur physique.
- **v2.1.0** — Ajout du chargeur **Linux Boot Protocol (`bzImage`)**, contrôleur série UART 8250, timer PIT 8254 et injecteur CPIO.
- **v3.0.0 (Édition 2130)** — Intégration du moteur natif **Hyper-V Type 1** pour exécuter n'importe quel OS graphique sans QEMU, conservation de QEMU en option, refonte **Cockpit 2130 Glassmorphism**, logo vectoriel 2130 et portail GitHub Pages.

## Démarrage Rapide (Windows 10/11)
1. Télécharge **`tunbox.exe`** depuis la section [Releases](https://github.com/chelbi-bk/tunbox-studio/releases/latest) *(ou compile avec `scripts\build_windows.bat`)*.
2. *(Pour Hyper-V Natif sous Windows 10/11 Pro/Enterprise)* Active Hyper-V si besoin :
   ```powershell
   Enable-WindowsOptionalFeature -Online -FeatureName Microsoft-Hyper-V -All
   ```
3. Lance **`scripts\lancer_tunbox_admin.bat`** (ou clic droit sur `tunbox.exe` -> *Exécuter en tant qu'administrateur*).
4. Clique sur **＋ Asna3 VM Jdida**, choisis **⚡ Hyper-V Natif (0% QEMU)** ou **🔧 QEMU Turbo (Option)**, sélectionne ton ISO et clique sur **▶ Khaddem** !

## Licence
Distribué sous licence **MIT** — voir le fichier [`LICENSE`](LICENSE).
