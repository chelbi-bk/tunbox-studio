package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"tunbox/internal/hyperv"
	"tunbox/internal/native"
	"tunbox/internal/portable"
	"tunbox/internal/ui"
	"tunbox/internal/vm"
	"tunbox/internal/winapp"
)

const version = "3.2.0-NativeDesktop-Portable"

func printHelp() {
	fmt.Printf("TunBox Studio v%s — Application Desktop Portable & Admin (Tri-Moteur)\n\n", version)
	fmt.Println("Utilisation :")
	fmt.Println("  tunbox.exe                              -> Lance l'application Desktop autonome en Administrateur")
	fmt.Println("  tunbox.exe ui [--browser] [--port 8787] -> Lance l'interface (Desktop par défaut, ou --browser)")
	fmt.Println("  tunbox.exe thabet                       -> Diagnostic Tri-Moteur (Hyper-V + WHPX + QEMU)")
	fmt.Println("  tunbox.exe natif [--cycles 10000000]    -> Benchmark silicium TunCore WHPX (0% QEMU)")
	fmt.Println("  tunbox.exe linux-download               -> Telechargi Alpine Linux pour TunCore")
	fmt.Println("  tunbox.exe linux-natif [--ram 256]      -> Boot Linux natif TunCore (0% QEMU)")
	fmt.Println("  tunbox.exe warri                        -> Liste des VMs (Hyper-V + QEMU)")
	fmt.Println("  tunbox.exe khaddem <ism> / wa9ef <ism>  -> Demarrer / Arreter une VM")
	fmt.Println("  tunbox.exe na77i-iso <ism>              -> Ejecter ISO")
	fmt.Printf("\nDossier Portable : %s\n", portable.DataRoot())
}

func fail(err error, isGUI bool) {
	if isGUI && runtime.GOOS == "windows" {
		winapp.ShowErrorDialog("TunBox Studio v3.2 — Erreur", err.Error())
	} else {
		fmt.Fprintf(os.Stderr, "[GHALTA] %v\n", err)
	}
	os.Exit(1)
}

func hasFlag(args []string, target string) bool {
	for _, a := range args {
		if strings.EqualFold(a, target) {
			return true
		}
	}
	return false
}

func main() {
	isGUI := len(os.Args) < 2
	if !isGUI {
		winapp.AttachParentConsole()
	}

	// Élévation automatique Administrateur (UAC) sous Windows :
	// - Toujours active au double-clic sur tunbox.exe (mode Desktop)
	// - Ignorée pour help/version ou si --no-elevate est passé
	skipElevation := hasFlag(os.Args[1:], "--no-elevate")
	if !isGUI {
		c := strings.ToLower(os.Args[1])
		if c == "help" || c == "-h" || c == "--help" || c == "3awenni" || c == "version" || c == "-v" || c == "--version" {
			skipElevation = true
		}
	}
	if runtime.GOOS == "windows" && !skipElevation && !winapp.IsAdmin() {
		if winapp.RelaunchAsAdmin(os.Args[1:]) {
			os.Exit(0)
		}
		// Si l'utilisateur refuse l'UAC, on poursuit proprement en mode standard (QEMU / diagnostic)
	}

	if isGUI {
		if err := ui.Serve(0, true, false); err != nil {
			fail(err, true)
		}
		return
	}

	// Filtrer --no-elevate avant le parsing des sous-commandes
	cleanArgs := make([]string, 0, len(os.Args))
	for i, a := range os.Args {
		if i > 0 && strings.EqualFold(a, "--no-elevate") {
			continue
		}
		cleanArgs = append(cleanArgs, a)
	}
	if len(cleanArgs) < 2 {
		if err := ui.Serve(0, true, false); err != nil {
			fail(err, true)
		}
		return
	}

	cmd := strings.ToLower(cleanArgs[1])
	switch cmd {
	case "help", "-h", "--help", "3awenni":
		printHelp()

	case "version", "-v", "--version":
		fmt.Printf("TunBox Studio v%s (Portable=%v, Admin=%v)\n", version, portable.IsPortable(), winapp.IsAdmin())

	case "ui":
		fs := flag.NewFlagSet("ui", flag.ExitOnError)
		port := fs.Int("port", 8787, "Port HTTP")
		browser := fs.Bool("browser", false, "Ouvrir dans le navigateur web classique au lieu de la fenêtre Desktop")
		noOpen := fs.Bool("no-open", false, "Ne pas ouvrir d'interface automatiquement")
		_ = fs.Parse(cleanArgs[2:])
		desktopMode := !*browser && !*noOpen
		if err := ui.Serve(*port, desktopMode, !*noOpen); err != nil {
			fail(err, desktopMode)
		}

	case "thabet":
		hv := hyperv.CheckCapability()
		d := vm.RunDiagnostic()
		fmt.Println("=== Diagnostic Tri-Moteur TunBox Studio v3.2 [Desktop Portable] ===")
		fmt.Printf("Mode Portable             : %v (%s)\n", portable.IsPortable(), portable.DataRoot())
		fmt.Printf("Privilèges Administrateur : %v\n", winapp.IsAdmin())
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
		if len(cleanArgs) < 3 {
			fail(fmt.Errorf("a3tini ism el VM"), false)
		}
		ism := cleanArgs[2]
		if hyperv.Exists(ism) {
			if err := hyperv.StartVM(ism); err != nil {
				fail(err, false)
			}
		} else {
			if err := vm.StartVM(ism, false); err != nil {
				fail(err, false)
			}
		}
		fmt.Printf("[RUN] '%s' bdet tekhdem !\n", ism)

	case "wa9ef":
		if len(cleanArgs) < 3 {
			fail(fmt.Errorf("a3tini ism el VM"), false)
		}
		ism := cleanArgs[2]
		force := len(cleanArgs) > 3 && cleanArgs[3] == "--force"
		if hyperv.Exists(ism) {
			if err := hyperv.StopVM(ism, force); err != nil {
				fail(err, false)
			}
		} else {
			if err := vm.StopVM(ism, force); err != nil {
				fail(err, false)
			}
		}
		fmt.Printf("[STOP] '%s' we9fet.\n", ism)

	case "na77i-iso":
		if len(cleanArgs) < 3 {
			fail(fmt.Errorf("usage: tunbox na77i-iso <ism>"), false)
		}
		ism := cleanArgs[2]
		if hyperv.Exists(ism) {
			if _, err := hyperv.EjectISO(ism); err != nil {
				fail(err, false)
			}
		} else {
			if _, err := vm.EjectISO(ism); err != nil {
				fail(err, false)
			}
		}
		fmt.Printf("[MREIGUEL] ISO tna77at men '%s'.\n", ism)

	case "linux-download":
		fmt.Println("[TunCore] Téléchargement d'Alpine Linux officiel...")
		assets, err := native.DownloadAlpineAssets()
		if err != nil {
			fail(err, false)
		}
		fmt.Printf("[MREIGUEL] Noyau: %s (%.1f Mo) | Initramfs: %s (%.1f Mo)\n",
			assets.KernelPath, assets.KernelSizeMB, assets.InitramfsPath, assets.InitramfsSizeMB)

	case "linux-natif":
		fs := flag.NewFlagSet("linux-natif", flag.ExitOnError)
		ram := fs.Int("ram", 256, "RAM Mo")
		kernel := fs.String("kernel", "", "Noyau bzImage")
		initrd := fs.String("initrd", "", "Initramfs")
		cmdline := fs.String("cmdline", native.DefaultLinuxCmdline, "Cmdline")
		_ = fs.Parse(cleanArgs[2:])
		if err := native.StartLinuxVM(native.LinuxBootConfig{
			KernelPath: *kernel, InitramfsPath: *initrd, MemoryMB: *ram, Cmdline: *cmdline, InjectShell: true,
		}); err != nil {
			fail(err, false)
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
		_ = fs.Parse(cleanArgs[2:])
		res := native.RunNativeGuest(uint32(*cycles), *binPath)
		if !res.Success {
			fail(fmt.Errorf("%s", res.Error), false)
		}
		fmt.Printf("[MREIGUEL] %.2f ms | %.1f MIPS | RAX=%d\n%s", res.ElapsedMs, res.ThroughputMHz, res.ResultRAX, res.SerialOutput)

	default:
		printHelp()
		os.Exit(1)
	}
}
