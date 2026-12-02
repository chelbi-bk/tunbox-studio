# TunBox Studio 5.0 — Kerkennah Edition

**TunBox Studio 5.0 Kerkennah** is a next-generation, autonomous, portable Tri-Engine Desktop Hypervisor built in pure Go (`CGO_ENABLED=0`) for Windows. Born in Tunisia and engineered for the international market, it unifies **Hyper-V Type 1**, **QEMU Turbo (VNC/QMP)**, and **TunCore Silicon (Direct `WinHvPlatform.dll` WHPX)** inside a single, ultra-responsive Win32 WebView2 desktop cockpit.

## What's New in 5.0 Kerkennah

* **Kerkennah Cyber-Oasis Design System:** Custom Mediterranean-futuristic 8-point compass & silicon emblem, abyssal navy glassmorphism, lagoon turquoise & sun-gold highlights, and full trilingual UI (**Derja / Français / English**).
* **⌘ Command Palette (`Ctrl+K`):** Instant keyboard-driven navigation to search VMs, start/stop machines, open Blueprints, or jump to TunCore Silicon Lab.
* **🏝 Kerkennah 1-Click Blueprints:** Pre-calibrated hardware & network templates for *Linux Workstations*, *Air-Gap CyberSec Sandboxes*, *DevOps/Docker Nested Labs*, and *Telecom / 5G Core Network Labs*.
* **Native Host Telemetry (`0% PowerShell`):** Live CPU cores and physical RAM monitoring via direct `kernel32.dll` (`GlobalMemoryStatusEx`) calls.
* **📦 Portable VM Blueprints (`.tunbox.json`):** Export any VM's complete specification as a shareable JSON profile.
* **Hardened Core & Zero Orphan Processes:** Win32 single-instance mutex (`CreateMutexW`), clean worker teardown on exit, atomic mouse clicks, marshaled PS/2 scancodes, direct `↵ Exécuter` terminal bar, and live Guest IPv4 detection.

## Quick Build & Run (Windows)

1. Run `scripts\clean_tunbox.bat` if upgrading from an older build.
2. Run `scripts\build_windows.bat` to compile `dist\tunbox.exe`.
3. Launch `dist\tunbox.exe` (portable data is stored in `TunBox-Data\` while keeping compatibility with `~/.tunbox`).
