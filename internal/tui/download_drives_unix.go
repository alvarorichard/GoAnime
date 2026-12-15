//go:build !windows

package tui

import "os"

// Mounted disks appear under /Volumes on macOS, and commonly /media,
// /run/media or /mnt on Linux. Other mount points are reachable from /.
func localDrives() []libraryRow {
	return mountedLocations([]string{"/Volumes", "/media", "/run/media", "/mnt"})
}

func mountedLocations(candidates []string) []libraryRow {
	rows := []libraryRow{{path: "/", label: uiText("Computer  /", "Computador  /")}}
	for _, base := range candidates {
		if info, err := os.Lstat(base); err == nil && info.IsDir() {
			rows = append(rows, libraryRow{path: base, label: uiText("Disks  ", "Discos  ") + base})
		}
	}
	return rows
}
