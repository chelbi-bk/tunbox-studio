# TunBox Native WHPX Validation on Windows

## 1. Extract the project

Extract the hardened ZIP to a writable folder, for example:

```text
D:\Dev\TunBox
```

Do not place it initially under `C:\Program Files` because portable data and build output must be writable.

## 2. Install prerequisites

Install:

- Windows 10 or Windows 11, 64-bit;
- Go 1.22 or newer: <https://go.dev/dl/>;
- Windows Hypervisor Platform;
- hardware virtualization enabled in BIOS/UEFI.

The script can report feature status, but enabling Windows features and rebooting should be done by the administrator. In an elevated PowerShell window, the optional commands are:

```powershell
Enable-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform -All
```

For the Hyper-V engine itself, Windows Pro/Enterprise/Education may also use:

```powershell
Enable-WindowsOptionalFeature -Online -FeatureName Microsoft-Hyper-V-All -All
```

Reboot after changing features.

## 3. Run the automated validation

Open PowerShell in the extracted project directory and run:

```powershell
Set-ExecutionPolicy -Scope Process Bypass
.\scripts\validate_windows.ps1
```

To force a fresh Alpine kernel/initramfs download:

```powershell
.\scripts\validate_windows.ps1 -DownloadAssets
```

To test with more memory and a longer boot window:

```powershell
.\scripts\validate_windows.ps1 -RamMB 512 -BootSeconds 60
```

The script will:

1. check Windows and 64-bit support;
2. check Go;
3. inspect WHPX/Hyper-V feature state;
4. download pinned Go modules;
5. run Go tests;
6. build a console-visible Windows executable;
7. download or validate Alpine Linux assets;
8. run the TunBox capability diagnostic;
9. launch the native Linux WHPX path;
10. inject a guest self-test through COM1 after `/tunbox-init` starts;
11. verify the guest shell, `/proc/partitions`, and a VirtIO block device;
12. capture stdout/stderr and acceptance markers into a `validation-YYYYMMDD-HHMMSS` folder.

## 4. What to send for debugging

If validation fails, compress and send the complete generated folder:

```text
validation-YYYYMMDD-HHMMSS.zip
```

The most important files are:

- `go-test.txt`
- `go-build-windows.txt`
- `thabbet.txt`
- `native-linux.combined.txt`
- `acceptance-markers.json`
- `systeminfo.txt`

Do not send private disk images, ISO files, or credentials.

## 5. Expected result

A successful end-to-end native boot must contain markers similar to:

```text
Linux version 6.18...
BIOS-e820: ... usable
legacy console [ttyS0] enabled
Boot 100% natif WHPX
Disque VirtIO-Blk attaché
TunBox Linux v2.1
TUNBOX_SELFTEST_BEGIN
/dev/vda
TUNBOX_SELFTEST_END
```

The command line also declares the device explicitly with `virtio_mmio.device=0x1000@0xD0000000:5`, because this runtime intentionally does not provide PCI or ACPI discovery. Warnings about TSC calibration are diagnostic when Linux selects the jiffies fallback; the validator still treats a missing guest block device or incomplete self-test as a failure.
