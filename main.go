package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"tunbox/internal/hyperv"
	"tunbox/internal/native"
	"tunbox/internal/ui"
	"tunbox/internal/vm"
)

const version = "3.0.0-2130"

func printHelp() {
	fmt.Printf("TunBox Studio v%s — Tri-Engine Hypervisor (Hyper-V Natif · TunCore WHPX · QEMU Option)\n\n", version)
	fmt.Println("Commandes :")
	fmt.Println("  tunbox                                  -> 7el Cockpit 2130 (Interface graphique)")
	fmt.Println("  tunbox thabet                           -> Diagnostic Tri-Moteur (Hyper-V + WHPX + QEMU)")
	fmt.Println("  tunbox natif [--cycles 10000000]        -> Benchmark silicium TunCore WHPX (0% QEMU)")
	fmt.Println("  tunbox linux-download                   -> Telechargi Alpine Linux pour TunCore")
	fmt.Println("  tunbox linux-natif [--ram 256]          -> Boot Linux natif TunCore (0% QEMU)")
	fmt.Println("  tunbox warri                            -> Liste des VMs (Hyper-V + QEMU)")
	fmt.Println("  tunbox khaddem <ism> / wa9ef <ism>      -> Demarrer / Arreter une VM")
	fmt.Println("  tunbox na77i-iso <ism>                  -> Ejecter ISO")
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "[GHALTA] %v\n", err)
	os.Exit(1)
}

func main() {
	if len(os.Args) < 2 {
		if err := ui.Serve(8787, true); err != nil {
			fail(err)
		}
		return
	}

	cmd := strings.ToLower(os.Args[1])
	switch cmd {
	case "help", "-h", "--help", "3awenni":
		printHelp()

	case "version", "-v", "--version":
		fmt.Printf("TunBox Studio v%s\n", version)

	case "ui":
		fs := flag.NewFlagSet("ui", flag.ExitOnError)
		port := fs.Int("port", 8787, "Port HTTP")
		noOpen := fs.Bool("no-open", false, "Sans ouvrir le navigateur")
		_ = fs.Parse(os.Args[2:])
		if err := ui.Serve(*port, !*noOpen); err != nil {
			fail(err)
		}

	case "thabet":
		hv := hyperv.CheckCapability()
		d := vm.RunDiagnostic()
		fmt.Println("=== Diagnostic Tri-Moteur TunBox Studio v3.0 [2130] ===")
		fmt.Printf("1. Hyper-V Natif (Type 1) : %s\n", hv.Message)
		fmt.Printf("2. TunCore WHPX (Silicium): %s\n", d.NativeCap.Message)
		if d.QEMUPath != "" {
			fmt.Printf("3. QEMU Option (QCOW2)    : [OK] %s (%s)\n", d.QEMUPath, d.QEMUVersion)
		} else {
			fmt.Println("3. QEMU Option (QCOW2)    : [Optionnel] Non installé")
		}

	case "warri":
		if hvs, err := hyperv.GetAllStatus(); err == nil {
			for _, h := range hvs {
				fmt.Printf("[HYPER-V] %-18s %-10s %-8s %d vCPU  %d Mo  CPU:%d%%\n", h.Ism, h.Etat, h.TypeOS, h.Mokh, h.DhakraMB, h.CPUUsage)
			}
		}
		if qvms, err := vm.GetAllStatus(); err == nil {
			for _, q := range qvms {
				fmt.Printf("[QEMU]    %-18s %-10s %-8s %d vCPU  %d Mo\n", q.Ism, q.Etat, q.TypeOS, q.Mokh, q.DhakraMB)
			}
		}

	case "khaddem":
		if len(os.Args) < 3 {
			fail(fmt.Errorf("a3tini ism el VM"))
		}
		ism := os.Args[2]
		if hyperv.Exists(ism) {
			if err := hyperv.StartVM(ism); err != nil {
				fail(err)
			}
		} else {
			if err := vm.StartVM(ism, false); err != nil {
				fail(err)
			}
		}
		fmt.Printf("[RUN] '%s' bdet tekhdem !\n", ism)

	case "wa9ef":
		if len(os.Args) < 3 {
			fail(fmt.Errorf("a3tini ism el VM"))
		}
		ism := os.Args[2]
		force := len(os.Args) > 3 && os.Args[3] == "--force"
		if hyperv.Exists(ism) {
			if err := hyperv.StopVM(ism, force); err != nil {
				fail(err)
			}
		} else {
			if err := vm.StopVM(ism, force); err != nil {
				fail(err)
			}
		}
		fmt.Printf("[STOP] '%s' we9fet.\n", ism)

	case "na77i-iso":
		if len(os.Args) < 3 {
			fail(fmt.Errorf("usage: tunbox na77i-iso <ism>"))
		}
		ism := os.Args[2]
		if hyperv.Exists(ism) {
			if _, err := hyperv.EjectISO(ism); err != nil {
				fail(err)
			}
		} else {
			if _, err := vm.EjectISO(ism); err != nil {
				fail(err)
			}
		}
		fmt.Printf("[MREIGUEL] ISO tna77at men '%s'.\n", ism)

	case "linux-download":
		fmt.Println("[TunCore] Téléchargement d'Alpine Linux officiel...")
		assets, err := native.DownloadAlpineAssets()
		if err != nil {
			fail(err)
		}
		fmt.Printf("[MREIGUEL] Noyau: %s (%.1f Mo) | Initramfs: %s (%.1f Mo)\n",
			assets.KernelPath, assets.KernelSizeMB, assets.InitramfsPath, assets.InitramfsSizeMB)

	case "linux-natif":
		fs := flag.NewFlagSet("linux-natif", flag.ExitOnError)
		ram := fs.Int("ram", 256, "RAM Mo")
		kernel := fs.String("kernel", "", "Noyau bzImage")
		initrd := fs.String("initrd", "", "Initramfs")
		cmdline := fs.String("cmdline", native.DefaultLinuxCmdline, "Cmdline")
		_ = fs.Parse(os.Args[2:])
		if err := native.StartLinuxVM(native.LinuxBootConfig{
			KernelPath: *kernel, InitramfsPath: *initrd, MemoryMB: *ram, Cmdline: *cmdline, InjectShell: true,
		}); err != nil {
			fail(err)
		}
		go func() {
			sc := bufio.NewScanner(os.Stdin)
			for sc.Scan() {
				_ = native.SendLinuxInput(sc.Text() + "\n")
			}
		}()
		printed := 0
		for {
			st := native.GetLinuxStatus()
			if len(st.Output) > printed {
				fmt.Print(st.Output[printed:])
				printed = len(st.Output)
			}
			if !st.Running {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}

	case "natif":
		fs := flag.NewFlagSet("natif", flag.ExitOnError)
		cycles := fs.Uint("cycles", 10000000, "Cycles")
		binPath := fs.String("bin", "", "Binaire .bin")
		_ = fs.Parse(os.Args[2:])
		res := native.RunNativeGuest(uint32(*cycles), *binPath)
		if !res.Success {
			fail(fmt.Errorf("%s", res.Error))
		}
		fmt.Printf("[MREIGUEL] %.2f ms | %.1f MIPS | RAX=%d\n%s", res.ElapsedMs, res.ThroughputMHz, res.ResultRAX, res.SerialOutput)

	default:
		printHelp()
		os.Exit(1)
	}
}
