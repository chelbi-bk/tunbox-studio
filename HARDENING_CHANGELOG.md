# TunBox Studio — First Hardening Pass

## Changes implemented

- Added a pinned `github.com/jchv/go-webview2` dependency and generated module checksums.
- Added per-process local API session authentication using a cryptographically random token exchanged for an HttpOnly SameSite cookie.
- Added Origin validation for mutating API requests.
- Added a 64 MiB global request-body limit and HTTP server timeouts.
- Added keyboard IRQ 1 and mouse IRQ 12 delivery after PS/2 input injection.
- Added VirtIO-Blk queue-size limits, descriptor-chain cycle detection, guest-memory bounds checks, request-type validation, sector validation, and backing-disk capacity enforcement.
- Added the missing non-Windows `hyperv.LoadConfig` stub required by the shared UI package.
- Added a synchronized PIT 8254 model with programmable channel 0/2 modes, reload handling, and guest-configured IRQ0 generation.
- Added a stateful master/slave 8259 PIC model with ICW2/ICW3/ICW4 initialization, masks, pending IRQs, vector remapping, and EOI handling.
- Added CMOS/RTC registers for guest time/date reads, BCD/binary mode handling, status registers, and century support.
- Added `clocksource=jiffies lpj=10000000` to the default native Linux command line as a deterministic fallback when WHPX exposes no PIT/HPET/PM timer reference.
- Added `virtio_mmio.device=0x1000@0xD0000000:5` to explicitly register the native block device in Linux guests without PCI/ACPI discovery.
- Added regression tests covering PIT programming/ticks, PIC initialization and IRQ routing, and RTC status/time reads.
- Added `linux-natif --self-test` and Windows acceptance checks for the injected shell, `/proc/partitions`, and guest VirtIO block-device visibility.
- Made Alpine asset download idempotent: valid existing kernel/initramfs files are reused, stale `.tmp` files are removed, and the downloader no longer attempts to replace an open kernel unnecessarily.
- Corrected WHPX `WHV_MEMORY_ACCESS_CONTEXT` decoding: `AccessInfo` and GPA are at exit-context offsets 68 and 72, not 48 and 56; this fixes bogus MMIO addresses and allows VirtIO-MMIO emulation to receive Linux accesses.
- Connected the native Linux UI surface end-to-end: framebuffer stream auto-activation on VM start, PS/2 key press/release delivery, and secured PS/2 mouse motion/button delivery through the browser panel.
- Formatted all modified Go files.

## Validation

The following commands pass in the sandbox:

```text
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -exec=true ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...
go vet ./...
```

The Windows test command compiles the Windows test binaries and uses a no-op executor because this Linux sandbox cannot execute `.exe` files. This validates compilation and static checks; it does not replace execution on a Windows host with WHPX, Hyper-V, WebView2 Runtime, and real guest kernel/initramfs assets.
