[CmdletBinding()]
param(
    [string]$ProjectRoot = (Split-Path -Parent $PSScriptRoot),
    [int]$RamMB = 256,
    [int]$BootSeconds = 30,
    [switch]$DownloadAssets,
    [switch]$SkipBuild,
    [switch]$KeepRunning
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

function Write-Step([string]$Message) {
    Write-Host "`n==> $Message" -ForegroundColor Cyan
}

function Write-Check([bool]$Ok, [string]$Message) {
    if ($Ok) {
        Write-Host "[OK]   $Message" -ForegroundColor Green
    } else {
        Write-Host "[WARN] $Message" -ForegroundColor Yellow
    }
}

$ProjectRoot = (Resolve-Path $ProjectRoot).Path
$Dist = Join-Path $ProjectRoot 'dist'
$Data = Join-Path $Dist 'TunBox-Data'
$NativeLinux = Join-Path $Data 'native-linux'
$Bundle = Join-Path $ProjectRoot ("validation-" + (Get-Date -Format 'yyyyMMdd-HHmmss'))
New-Item -ItemType Directory -Force -Path $Bundle | Out-Null

Write-Host 'TunBox Studio — Windows Native WHPX Validation' -ForegroundColor White
Write-Host "Project: $ProjectRoot"
Write-Host "Bundle : $Bundle"

Write-Step 'Checking Windows and architecture'
Write-Check ($env:OS -eq 'Windows_NT') 'Windows host detected'
Write-Check ([Environment]::Is64BitOperatingSystem) '64-bit operating system'
Write-Check ([Environment]::Is64BitProcess) '64-bit PowerShell process'

Write-Step 'Checking required tools'
$go = Get-Command go.exe -ErrorAction SilentlyContinue
Write-Check ($null -ne $go) 'Go is installed'
if ($null -eq $go) {
    throw 'Go is required. Install Go 1.22 or newer, then reopen PowerShell.'
}
$goVersion = (& go version 2>&1 | Out-String).Trim()
$goVersion | Tee-Object -FilePath (Join-Path $Bundle 'go-version.txt')

Write-Step 'Checking Windows virtualization features'
$hvPlatform = Get-WindowsOptionalFeature -Online -FeatureName HypervisorPlatform -ErrorAction SilentlyContinue
$hyperV = Get-WindowsOptionalFeature -Online -FeatureName Microsoft-Hyper-V-All -ErrorAction SilentlyContinue
Write-Check (($null -ne $hvPlatform) -and ($hvPlatform.State -eq 'Enabled')) 'Windows Hypervisor Platform enabled'
Write-Check (($null -ne $hyperV) -and ($hyperV.State -eq 'Enabled')) 'Hyper-V feature enabled (optional for TunCore, required for Hyper-V engine)'

$systemInfo = systeminfo.exe 2>&1 | Out-String
$systemInfo | Set-Content -Encoding UTF8 (Join-Path $Bundle 'systeminfo.txt')
$systemInfo | Select-String -Pattern 'Hyper-V Requirements|Virtualization Enabled In Firmware|A hypervisor has been detected' | ForEach-Object { $_.Line }

Write-Step 'Preparing deterministic build'
Push-Location $ProjectRoot
try {
    if (-not $SkipBuild) {
        & go mod download
        if ($LASTEXITCODE -ne 0) { throw 'go mod download failed.' }
        & gofmt -w internal\ui\server.go internal\native\linux_windows.go internal\native\virtio_blk.go internal\hyperv\manager_stub.go
        if ($LASTEXITCODE -ne 0) { throw 'gofmt failed.' }
        & go test ./... 2>&1 | Tee-Object -FilePath (Join-Path $Bundle 'go-test.txt')
        if ($LASTEXITCODE -ne 0) { throw 'Linux-side Go tests failed.' }
        $env:GOOS = 'windows'
        $env:GOARCH = 'amd64'
        $env:CGO_ENABLED = '0'
        New-Item -ItemType Directory -Force -Path $Dist | Out-Null
        & go build -trimpath -ldflags='-s -w' -o (Join-Path $Dist 'tunbox-validation.exe') .\cmd\tunbox 2>&1 | Tee-Object -FilePath (Join-Path $Bundle 'go-build-windows.txt')
        if ($LASTEXITCODE -ne 0) { throw 'Windows build failed.' }
        Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
    }
} finally {
    Pop-Location
}

$exe = Join-Path $Dist 'tunbox-validation.exe'
Write-Check (Test-Path $exe) "Validation executable exists: $exe"
if (-not (Test-Path $exe)) { throw 'Validation executable was not created.' }

Write-Step 'Preparing native Linux assets'
New-Item -ItemType Directory -Force -Path $NativeLinux | Out-Null
$kernel = Join-Path $NativeLinux 'vmlinuz-virt'
$initrd = Join-Path $NativeLinux 'initramfs-virt'
if ($DownloadAssets -or -not (Test-Path $kernel) -or -not (Test-Path $initrd)) {
    Write-Host 'Downloading official Alpine assets through TunBox...' -ForegroundColor Gray
    & $exe linux-download --no-elevate 2>&1 | Tee-Object -FilePath (Join-Path $Bundle 'linux-download.txt')
    if ($LASTEXITCODE -ne 0) { throw 'TunBox Linux asset download failed.' }
}
Write-Check (Test-Path $kernel) 'Linux kernel exists'
Write-Check (Test-Path $initrd) 'Linux initramfs exists'

if (Test-Path $kernel) {
    (Get-FileHash $kernel -Algorithm SHA256).Hash | Set-Content (Join-Path $Bundle 'vmlinuz-virt.sha256')
}
if (Test-Path $initrd) {
    (Get-FileHash $initrd -Algorithm SHA256).Hash | Set-Content (Join-Path $Bundle 'initramfs-virt.sha256')
}

Write-Step 'Running TunBox capability diagnostic'
& $exe thabbet --no-elevate 2>&1 | Tee-Object -FilePath (Join-Path $Bundle 'thabbet.txt')

Write-Step 'Launching native Linux WHPX boot test'
$cmdline = 'console=ttyS0,115200n8 earlycon=uart8250,io,0x3f8,115200n8 nokaslr acpi=off reboot=k panic=1 clocksource=jiffies lpj=10000000 virtio_mmio.device=0x1000@0xD0000000:5 rdinit=/tunbox-init'
$stdout = Join-Path $Bundle 'native-linux.stdout.txt'
$stderr = Join-Path $Bundle 'native-linux.stderr.txt'
$args = @('linux-natif', '--no-elevate', '--self-test', '--ram', "$RamMB", '--kernel', $kernel, '--initrd', $initrd, '--cmdline', $cmdline)

$proc = Start-Process -FilePath $exe -ArgumentList $args -WorkingDirectory $ProjectRoot -RedirectStandardOutput $stdout -RedirectStandardError $stderr -PassThru
Write-Host "Process ID: $($proc.Id)"
Start-Sleep -Seconds $BootSeconds

if (-not $proc.HasExited) {
    Write-Host "Boot window reached $BootSeconds seconds; capturing current output." -ForegroundColor Yellow
    if (-not $KeepRunning) {
        Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
        Write-Host 'Validation process stopped. This is not a guest poweroff test.' -ForegroundColor Yellow
    } else {
        Write-Host 'Process left running because -KeepRunning was specified.' -ForegroundColor Yellow
    }
} else {
    Write-Host "Process exited with code $($proc.ExitCode)." -ForegroundColor Yellow
}

$combined = Join-Path $Bundle 'native-linux.combined.txt'
@(
    '=== STDOUT ==='
    if (Test-Path $stdout) { Get-Content $stdout }
    '=== STDERR ==='
    if (Test-Path $stderr) { Get-Content $stderr }
) | Set-Content -Encoding UTF8 $combined

$bootText = if (Test-Path $combined) { Get-Content $combined -Raw } else { '' }
$markers = @{
    'Linux version' = $bootText.Contains('Linux version')
    'E820 usable memory' = $bootText.Contains('BIOS-e820')
    'serial console' = $bootText.Contains('ttyS0')
    'native WHPX' = $bootText.Contains('Boot 100% natif WHPX')
    'VirtIO disk' = $bootText.Contains('Disque VirtIO-Blk attaché')
    'guest shell' = $bootText.Contains('TunBox Linux v2.1')
    'guest self-test' = $bootText.Contains('TUNBOX_SELFTEST_BEGIN') -and $bootText.Contains('TUNBOX_SELFTEST_END')
    'guest block device' = $bootText.Contains('/dev/vda') -or $bootText.Contains('virtio_blk')
    'timer warning' = $bootText.Contains('Failed to register legacy timer interrupt')
    'PIT calibration warning' = $bootText.Contains('Unable to calibrate against PIT')
}
$markers | ConvertTo-Json | Set-Content -Encoding UTF8 (Join-Path $Bundle 'acceptance-markers.json')
foreach ($entry in $markers.GetEnumerator()) {
    if ($entry.Key -like '*warning*') {
        Write-Check (-not $entry.Value) $entry.Key
    } else {
        Write-Check $entry.Value $entry.Key
    }
}
$required = @('Linux version', 'E820 usable memory', 'serial console', 'native WHPX', 'VirtIO disk', 'guest shell', 'guest self-test', 'guest block device')
$missing = @($required | Where-Object { -not $markers[$_] })
if ($missing.Count -gt 0) {
    throw "Native Linux end-to-end acceptance failed. Missing markers: $($missing -join ', ')"
}

Write-Step 'Validation complete'
Write-Host "Diagnostic bundle: $Bundle" -ForegroundColor Green
Write-Host 'Send the entire validation-* folder when requesting the next native runtime fix.'
