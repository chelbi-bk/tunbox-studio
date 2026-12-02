// Copyright (C) 2026 chelbi-bk (TunBox Studio)
// SPDX-License-Identifier: LicenseRef-TunBox-NonCommercial-1.0 OR LicenseRef-TunBox-Commercial
// See LICENSE, COMMERCIAL_LICENSE.md, and TRADEMARK.md for full terms.

package portable

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	once       sync.Once
	dataRoot   string
	legacyRoot string
	isPortable bool
)

func isWritableDir(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	probe := filepath.Join(dir, ".tunbox-write-test")
	if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		return false
	}
	_ = os.Remove(probe)
	return true
}

func initPaths() {
	once.Do(func() {
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			legacyRoot = filepath.Join(home, ".tunbox")
		} else {
			legacyRoot = filepath.Join(".", ".tunbox")
		}

		if custom := strings.TrimSpace(os.Getenv("TUNBOX_HOME")); custom != "" {
			dataRoot = custom
			isPortable = true
			return
		}

		if exe, err := os.Executable(); err == nil {
			exeDir := filepath.Dir(exe)
			candidate := filepath.Join(exeDir, "TunBox-Data")
			if isWritableDir(candidate) {
				dataRoot = candidate
				isPortable = true
				return
			}
		}

		dataRoot = legacyRoot
		isPortable = false
	})
}

// DataRoot retourne le dossier principal de données (TunBox-Data à côté de tunbox.exe en mode portable).
func DataRoot() string {
	initPaths()
	return dataRoot
}

// LegacyRoot retourne l'ancien dossier ~/.tunbox pour conserver la compatibilité avec les VMs déjà créées.
func LegacyRoot() string {
	initPaths()
	return legacyRoot
}

// IsPortable indique si les données sont stockées à côté de l'exécutable (mode portable).
func IsPortable() bool {
	initPaths()
	return isPortable
}

// SubDir retourne un sous-dossier dans DataRoot (ex: "hyperv", "vms", "native-linux", "ui-runtime").
func SubDir(name string) string {
	return filepath.Join(DataRoot(), name)
}

// AllSubDirs retourne le sous-dossier portable et, s'il existe et diffère, l'ancien sous-dossier ~/.tunbox.
func AllSubDirs(name string) []string {
	primary := filepath.Join(DataRoot(), name)
	dirs := []string{primary}
	leg := filepath.Join(LegacyRoot(), name)
	if !strings.EqualFold(filepath.Clean(primary), filepath.Clean(leg)) {
		if st, err := os.Stat(leg); err == nil && st.IsDir() {
			dirs = append(dirs, leg)
		}
	}
	return dirs
}

// ResolveVMDir cherche une VM existante dans le dossier portable puis dans ~/.tunbox ;
// sinon retourne son futur emplacement dans le dossier portable.
func ResolveVMDir(sub, ism string) string {
	primary := filepath.Join(DataRoot(), sub, ism)
	if _, err := os.Stat(filepath.Join(primary, "config.json")); err == nil {
		return primary
	}
	leg := filepath.Join(LegacyRoot(), sub, ism)
	if !strings.EqualFold(filepath.Clean(primary), filepath.Clean(leg)) {
		if _, err := os.Stat(filepath.Join(leg, "config.json")); err == nil {
			return leg
		}
	}
	return primary
}
