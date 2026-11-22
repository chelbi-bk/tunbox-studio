# TunBox Studio v1.0 — Hyperviseur Type 2 bel Derja

Hyperviseur Type 2 complet en dialecte tunisien avec interface graphique embarquée, CLI en Derja, contrôle QMP, gestion QCOW2 (snapshots, clonage, redimensionnement) et accélération matérielle automatique (`WHPX` / `KVM` / `HVF`).

## Obtenir `tunbox.exe`

### 1. En local sur Windows (10 secondes)
1. Installe Go (`https://go.dev/dl/`).
2. Double-clique sur `scripts\build_windows.bat` -> génère `dist\tunbox.exe`.

### 2. Sans installer Go (GitHub Actions)
1. Pousse ce dossier sur un dépôt GitHub.
2. Onglet **Actions** -> **Build TunBox (.exe)** -> **Run workflow**.
3. Télécharge l'artifact `TunBox-Windows-x64` (`tunbox.exe`).

## Moteur QEMU requis
Installe QEMU pour Windows (`https://qemu.weilnetz.de/w64/`). TunBox le détecte automatiquement dans `C:\Program Files\qemu`, dans le `PATH`, ou dans un dossier `qemu\` placé à côté de `tunbox.exe`.
