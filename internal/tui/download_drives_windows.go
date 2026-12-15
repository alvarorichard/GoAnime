package tui

import "golang.org/x/sys/windows"

// Enumerate drive letters without polling disconnected network shares.
func localDrives() []libraryRow {
	var rows []libraryRow
	mask, _ := windows.GetLogicalDrives()
	for i := range 26 {
		if mask&(1<<i) != 0 {
			drive := string(rune('A'+i)) + ":\\"
			rows = append(rows, libraryRow{path: drive, label: uiText("Drive  ", "Unidade  ") + drive})
		}
	}
	return rows
}
