# TunBox Studio 5.0 Kerkennah — Engineering Audit

**Audit target:** `TunBox-Studio-v5.0-Kerkennah-Silicon-v2.zip`

**Scope:** repository structure, build metadata, native WHPX path, guest boot path, virtual devices, VM orchestration, HTTP API, and portability claims.

## Executive assessment

The repository contains a substantial Go implementation with four distinct engines:

- Hyper-V management through Windows PowerShell cmdlets;
- QEMU VM orchestration through `qemu-system-x86_64`, QMP, VNC, and `qemu-img`;
- a separate direct WHPX/TunCore benchmark path;
- a direct WHPX Linux boot path with custom UART, PIT, PS/2, framebuffer, and VirtIO-Blk code.

The product is **not currently a single dependency-free native hypervisor**. The WHPX-native path is separate from the general VM manager, which still requires external QEMU tooling. The repository is a promising prototype/research base, but it should not yet be described as production-grade or fully autonomous.

## Verified blockers

### P0 — Fresh checkout is not reproducibly buildable

`go.mod` contains only the module name and Go version, while `cmd/tunbox/main.go` imports `github.com/jchv/go-webview2`. The CI workflow and batch script mutate the module with `go get` and `go mod tidy` during the build. This means the checked-in source does not describe its own dependency graph and a clean offline or deterministic build is impossible.

**Required fix:** commit the resolved `require` and `go.sum`, pin versions, and make the build fail if the dependency graph changes unexpectedly. Decide whether the `rsrc` tool is a build-time dependency or replace it with a checked-in/reproducible resource step.

### P0 — Local control API has no application authentication

The main UI API binds to `127.0.0.1`, but it exposes VM start, stop, reset, disk resize, ISO selection, native guest execution, Linux boot, input injection, clipboard access, file sharing, and quit endpoints without an authentication token or Origin/CSRF policy. Any local process or browser page able to reach the listener can control the application.

**Required fix:** generate a per-launch cryptographically random bearer token, inject it into the desktop UI, require it on every `/api/*` request, validate `Origin`/`Sec-Fetch-Site` for browser requests, and use restrictive request limits. Keep TunShare’s separate PIN model isolated from the control API.

### P0 — Native Linux device model is incomplete for reliable Linux boot

The implementation maps and dispatches several devices, but the guest-visible platform is still a partial machine model. It does not yet provide a complete, tested interrupt controller/PCI/ACPI/RTC model, and unhandled exits are generally advanced or terminated rather than emulated. This can produce a kernel that appears to start but hangs or triple-faults on another kernel/configuration.

**Required fix:** define a supported guest contract, implement the minimum required devices completely, and add boot tests against pinned kernel/initramfs artifacts. Unsupported accesses must produce structured diagnostics rather than silently skipping the instruction.

### P0 — WHPX ABI is encoded as raw magic offsets

The WHPX run-exit context and register structures are represented through raw byte offsets and hand-written constants. This is fragile and makes it difficult to prove that instruction length, I/O direction, port number, MMIO GPA, and register values are read from the correct locations.

**Required fix:** define Go structs mirroring the Windows SDK ABI with compile-time size/offset assertions, isolate all WHPX ABI declarations in one package, and add Windows-only ABI tests. Every ignored HRESULT must become a checked operation or an explicitly documented best-effort operation.

## High-severity correctness issues

### P1 — Keyboard and mouse injection does not request an interrupt

`SendLinuxInput` pushes UART bytes and calls `requestIRQ(0x24)`. `SendLinuxScancodes` and `SendLinuxMouse` only enqueue data in `I8042`; they do not request the guest keyboard vector (`0x21`) or mouse vector (`0x2C`). A guest waiting in `HLT` or with interrupt-driven input may never wake to consume the data.

**Fix:** request the appropriate interrupt after enqueueing data, subject to the controller command-byte enable bits and a pending-interrupt policy.

### P1 — VirtIO-Blk request validation is insufficient

The VirtIO implementation validates guest-memory ranges in a limited way, but does not robustly validate descriptor-chain cycles, descriptor counts, request type, sector overflow, file-offset overflow, or writes beyond the declared disk capacity. A malformed or compromised guest can cause invalid requests or extend the backing file.

**Fix:** implement bounded chain walking with a visited bitmap, strict request-header/status descriptor validation, checked arithmetic, capacity enforcement, and explicit `IOERR` responses.

### P1 — Device state is not fully synchronized

`PIT8254` is accessed from the vCPU thread and host timer/input paths without a mutex. `linuxVMInstance.partition`, `running`, framebuffer pointer, and device lifetime also have mixed synchronization styles. The code uses a cancellation call while another thread may still be entering WHPX operations.

**Fix:** define ownership for every VM object, protect shared state consistently, and use a lifecycle state machine: `Created -> Starting -> Running -> Stopping -> Stopped/Failed`.

### P1 — Memory and input limits are not release-grade

The native API accepts arbitrary command-line text, scancode arrays, and paths. The share upload path uses multipart parsing with a large limit but `SaveUpload` itself does not enforce a strict maximum or protect against replacement of a regular file by a symlink. The main API has no general body-size middleware.

**Fix:** add endpoint-specific limits, reject symlinks and non-regular files, write uploads to temporary files, fsync/rename atomically, and apply quotas.

### P1 — Portable path selection can create data beside the executable

The application probes writability by creating a file beside the executable and then stores VM disks, logs, browser profiles, and shared files there. This is convenient for portable mode, but it creates permission, corruption, and accidental data-loss risks when the executable is in a protected or removable location.

**Fix:** make the storage policy explicit, use a safe per-user default, provide opt-in portable mode, and display the selected data root before destructive operations.

## Architecture/product mismatch

The general VM manager (`internal/vm`) explicitly launches QEMU and uses `qemu-img`; its VNC and QMP layers are QEMU-specific. Hyper-V uses PowerShell cmdlets. The direct WHPX implementation is limited to a separate native Linux path and benchmark payload.

Therefore the accurate product statement today is:

> TunBox Studio is a Windows desktop VM orchestrator with Hyper-V, optional QEMU, and an experimental/custom direct-WHPX Linux runtime.

To claim a fully autonomous native hypervisor, the QEMU-backed engine must be replaced by a complete native VM/device stack, or the product positioning must clearly separate the engines.

## Build/release gaps

- No checked-in `go.sum` or pinned WebView2 dependency.
- No unit tests, integration tests, Windows boot tests, race tests, or fuzz tests were found in the archive.
- The manifest hashes source files but does not describe a reproducible release build or signed binary.
- The build requires downloading dependencies and optionally the `rsrc` tool at build time.
- No code-signing, SBOM, provenance, or release verification step is present.
- The UI/API error messages are largely Tunisian dialect/French strings embedded in backend code, making independent localization difficult.
- The application requests administrator elevation broadly, including for operations that should not require it.

## Recommended implementation order

1. **Make the project build deterministically:** pin modules, commit `go.sum`, separate build tools, and add Linux compile plus Windows cross-build CI.
2. **Secure the local control plane:** per-launch token, Origin policy, body limits, request timeouts, and safe shutdown.
3. **Stabilize VM lifecycle:** explicit state machine, cancellation, worker ownership, and structured logs.
4. **Correct native device behavior:** interrupt injection, VirtIO validation, UART/PS2/PIT/RTC semantics, and ABI-safe WHPX exit decoding.
5. **Make Linux boot testable:** pinned Alpine assets with SHA-256 verification, boot smoke tests, serial readiness criteria, and deterministic poweroff.
6. **Define the product boundary:** either keep QEMU/Hyper-V as clearly labeled optional engines or fund the much larger native-device implementation required to remove them.
7. **Release hardening:** localization resources, signed installer/portable package, crash bundles, SBOM, compatibility matrix, and user-facing diagnostics.

## First practical milestone

The first milestone should be **“native Alpine boots reliably to a serial shell, accepts keyboard input, reads/writes a bounded VirtIO disk, renders a framebuffer, and powers off without orphaned resources.”** Only after that should the UI be marketed as a professional native hypervisor cockpit.
