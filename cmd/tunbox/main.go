package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"tunbox/internal/ui"
	"tunbox/internal/vm"
)

const version = "1.0.0"

func printHelp() {
	fmt.Printf("TunBox v%s — Hyperviseur Type 2 bel Derja Tounsiya\n\n", version)
	fmt.Println("Utilisation :")
	fmt.Println("  tunbox                                      -> 7el TunBox Studio (Interface graphique)")
	fmt.Println("  tunbox ui [--port 8787]                     -> 7el l'interface graphique 3la port mo3ayen")
	fmt.Println("  tunbox thabet                               -> Thabet mel machine w men QEMU (Diagnostic)")
	fmt.Println("  tunbox warri                                -> Warri el VMs el koll")
	fmt.Println("  tunbox asna3 --ism nom [options]            -> Asna3 VM jdida")
	fmt.Println("     --os linux|windows|autre (défaut: linux)")
	fmt.Println("     --mokh 2  --dhakra 2048  --disque 20  --iso chemin.iso")
	fmt.Println("     --ports \"2222:22,8088:80\"  --partage C:\\Dossier")
	fmt.Println("  tunbox khaddem <ism> [--vnc]                -> Demarri el VM")
	fmt.Println("  tunbox wa9ef <ism> [--force]                -> Wa9ef el VM (ACPI walla force)")
	fmt.Println("  tunbox pause <ism>                          -> 3alla9 el VM (Pause)")
	fmt.Println("  tunbox kammel <ism>                         -> Kammel el VM (Resume)")
	fmt.Println("  tunbox 3awed <ism>                          -> Redemarri el VM")
	fmt.Println("  tunbox na9el <source> <jdid>                -> Cloni el VM")
	fmt.Println("  tunbox kabber <ism> <+Go>                   -> Zid fi 7ajm el disque")
	fmt.Println("  tunbox taswira <ism> <tag>                  -> Khoudh snapshot")
	fmt.Println("  tunbox tsawer <ism>                         -> Warri el snapshots mta3 VM")
	fmt.Println("  tunbox rja3 <ism> <tag>                     -> Arja3 lel snapshot")
	fmt.Println("  tunbox fassakh-taswira <ism> <tag>          -> Fassakh snapshot")
	fmt.Println("  tunbox fassakh <ism>                        -> Fassakh el VM kamla")
	fmt.Println("  tunbox version                              -> Warri version TunBox")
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
		fmt.Printf("TunBox v%s\n", version)

	case "ui":
		fs := flag.NewFlagSet("ui", flag.ExitOnError)
		port := fs.Int("port", 8787, "Port HTTP local")
		noOpen := fs.Bool("no-open", false, "Ma t7ellech el navigateur automatiquement")
		_ = fs.Parse(os.Args[2:])
		if err := ui.Serve(*port, !*noOpen); err != nil {
			fail(err)
		}

	case "thabet":
		d := vm.RunDiagnostic()
		fmt.Println("=== Diagnostic Système TunBox ===")
		fmt.Printf("Système        : %s (%s) — %d cœurs CPU\n", d.OS, d.Arch, d.CPUHote)
		fmt.Printf("Accélération   : %s\n", d.AccelDefaut)
		fmt.Printf("Dossier VMs    : %s\n", d.DossierVMs)
		if d.QEMUPath != "" {
			fmt.Printf("QEMU           : [OK] %s (%s)\n", d.QEMUPath, d.QEMUVersion)
		} else {
			fmt.Println("QEMU           : [NA9ES] Ma l9itech qemu-system-x86_64")
		}
		if d.QEMUImgPath != "" {
			fmt.Printf("QEMU-IMG       : [OK] %s (%s)\n", d.QEMUImgPath, d.QEMUImgVersion)
		} else {
			fmt.Println("QEMU-IMG       : [NA9ES] Ma l9itech qemu-img")
		}
		fmt.Printf("Natija         : %s\n", d.Message)

	case "warri":
		vms, err := vm.GetAllStatus()
		if err != nil {
			fail(err)
		}
		if len(vms) == 0 {
			fmt.Println("[INFO] Ma famma 7atta VM taw. Asta3mel 'tunbox asna3 --ism test' walla 'tunbox ui'.")
			return
		}
		fmt.Printf("%-18s %-10s %-8s %-8s %-10s %-14s\n", "ISM", "ETAT", "OS", "MOKH", "DHAKRA", "DISQUE")
		fmt.Println(strings.Repeat("-", 74))
		for _, v := range vms {
			fmt.Printf("%-18s %-10s %-8s %-8d %-10s %d Go (%s)\n",
				v.Ism, v.Etat, v.TypeOS, v.Mokh, fmt.Sprintf("%d Mo", v.DhakraMB), v.DisqueGB, v.DisqueReel)
		}

	case "asna3":
		fs := flag.NewFlagSet("asna3", flag.ExitOnError)
		ism := fs.String("ism", "", "Ism el VM")
		typeOS := fs.String("os", "linux", "Type OS (linux, windows, autre)")
		mokh := fs.Int("mokh", 2, "Nombre de vCPU")
		dhakra := fs.Int("dhakra", 2048, "RAM en Mo")
		disque := fs.Int("disque", 20, "Disque en Go")
		iso := fs.String("iso", "", "Chemin vers ISO")
		ports := fs.String("ports", "", "Redirection ports ex: 2222:22")
		partage := fs.String("partage", "", "Dossier hôte partagé")
		aff := fs.String("affichage", "fenetre", "fenetre ou vnc")
		_ = fs.Parse(os.Args[2:])

		created, err := vm.CreateVM(vm.Config{
			Ism:           *ism,
			TypeOS:        *typeOS,
			Mokh:          *mokh,
			DhakraMB:      *dhakra,
			DisqueGB:      *disque,
			ISO:           *iso,
			Ports:         *ports,
			DossierPartag: *partage,
			Affichage:     *aff,
			Reseau:        "nat",
			Accel:         "auto",
		})
		if err != nil {
			fail(err)
		}
		fmt.Printf("[MREIGUEL] VM '%s' tasn3et (%s, %d vCPU, %d Mo RAM, %d Go Disque).\n",
			created.Ism, created.TypeOS, created.Mokh, created.DhakraMB, created.DisqueGB)

	case "khaddem":
		if len(os.Args) < 3 {
			fail(fmt.Errorf("a3tini ism el VM: tunbox khaddem <ism> [--vnc]"))
		}
		forceVNC := len(os.Args) > 3 && os.Args[3] == "--vnc"
		if err := vm.StartVM(os.Args[2], forceVNC); err != nil {
			fail(err)
		}
		fmt.Printf("[RUN] El VM '%s' bdet tekhdem ya ghali !\n", os.Args[2])

	case "wa9ef":
		if len(os.Args) < 3 {
			fail(fmt.Errorf("a3tini ism el VM: tunbox wa9ef <ism> [--force]"))
		}
		force := len(os.Args) > 3 && os.Args[3] == "--force"
		if err := vm.StopVM(os.Args[2], force); err != nil {
			fail(err)
		}
		fmt.Printf("[STOP] Ba3athna amr el wou9ouf lel VM '%s'.\n", os.Args[2])

	case "pause":
		if len(os.Args) < 3 {
			fail(fmt.Errorf("a3tini ism el VM"))
		}
		if err := vm.PauseVM(os.Args[2]); err != nil {
			fail(err)
		}
		fmt.Printf("[M3ALLAQ] El VM '%s' t3all9et (Pause).\n", os.Args[2])

	case "kammel":
		if len(os.Args) < 3 {
			fail(fmt.Errorf("a3tini ism el VM"))
		}
		if err := vm.ResumeVM(os.Args[2]); err != nil {
			fail(err)
		}
		fmt.Printf("[RUN] El VM '%s' kamlet tekhdem.\n", os.Args[2])

	case "3awed":
		if len(os.Args) < 3 {
			fail(fmt.Errorf("a3tini ism el VM"))
		}
		if err := vm.RebootVM(os.Args[2]); err != nil {
			fail(err)
		}
		fmt.Printf("[REBOOT] El VM '%s' 9a3da t3awed tdemarri.\n", os.Args[2])

	case "na9el":
		if len(os.Args) < 4 {
			fail(fmt.Errorf("usage: tunbox na9el <ism_source> <ism_jdid>"))
		}
		if _, err := vm.CloneVM(os.Args[2], os.Args[3]); err != nil {
			fail(err)
		}
		fmt.Printf("[MREIGUEL] VM '%s' tna9let fi '%s'.\n", os.Args[2], os.Args[3])

	case "kabber":
		if len(os.Args) < 4 {
			fail(fmt.Errorf("usage: tunbox kabber <ism> <Go_extra>"))
		}
		var extra int
		if _, err := fmt.Sscanf(os.Args[3], "%d", &extra); err != nil {
			fail(fmt.Errorf("3adad Go ghalet"))
		}
		cfg, err := vm.ResizeDisk(os.Args[2], extra)
		if err != nil {
			fail(err)
		}
		fmt.Printf("[MREIGUEL] Disque mta3 '%s' walla %d Go.\n", cfg.Ism, cfg.DisqueGB)

	case "taswira":
		if len(os.Args) < 4 {
			fail(fmt.Errorf("usage: tunbox taswira <ism> <tag>"))
		}
		if err := vm.CreateSnapshot(os.Args[2], os.Args[3]); err != nil {
			fail(err)
		}
		fmt.Printf("[MREIGUEL] Taswira '%s' tsajlet lel VM '%s'.\n", os.Args[3], os.Args[2])

	case "tsawer":
		if len(os.Args) < 3 {
			fail(fmt.Errorf("usage: tunbox tsawer <ism>"))
		}
		snaps, err := vm.ListSnapshots(os.Args[2])
		if err != nil {
			fail(err)
		}
		if len(snaps) == 0 {
			fmt.Println("[INFO] Ma famma 7atta taswira (snapshot) lel VM hedhi.")
			return
		}
		fmt.Printf("%-6s %-22s %-12s %-20s\n", "ID", "TAG", "TAILLE", "DATE")
		for _, s := range snaps {
			fmt.Printf("%-6s %-22s %-12s %-20s\n", s.ID, s.Tag, s.Taille, s.Date)
		}

	case "rja3":
		if len(os.Args) < 4 {
			fail(fmt.Errorf("usage: tunbox rja3 <ism> <tag>"))
		}
		if err := vm.RestoreSnapshot(os.Args[2], os.Args[3]); err != nil {
			fail(err)
		}
		fmt.Printf("[MREIGUEL] VM '%s' raj3et lel taswira '%s'.\n", os.Args[2], os.Args[3])

	case "fassakh-taswira":
		if len(os.Args) < 4 {
			fail(fmt.Errorf("usage: tunbox fassakh-taswira <ism> <tag>"))
		}
		if err := vm.DeleteSnapshot(os.Args[2], os.Args[3]); err != nil {
			fail(err)
		}
		fmt.Printf("[MREIGUEL] Taswira '%s' tfasskhet.\n", os.Args[3])

	case "fassakh":
		if len(os.Args) < 3 {
			fail(fmt.Errorf("a3tini ism el VM: tunbox fassakh <ism>"))
		}
		if err := vm.DeleteVM(os.Args[2]); err != nil {
			fail(err)
		}
		fmt.Printf("[MREIGUEL] El VM '%s' tfasskhet.\n", os.Args[2])

	default:
		fmt.Printf("[GHALTA] Amr '%s' ma na3rafouch.\n\n", cmd)
		printHelp()
		os.Exit(1)
	}
}
