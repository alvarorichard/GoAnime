package tui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/alvarorichard/Goanime/v2/internal/downloads"
)

type folderAction uint8

const (
	openFolder folderAction = iota
	useFolder
	createFolder
	upFolder
	showLocations
)

func (m *downloadBrowser) folders(dir string) {
	dir, err := m.lib.BrowseDir(dir)
	if err != nil {
		m.status = folderError(err)
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		m.status = folderError(err)
		return
	}
	if !m.choosing {
		m.previousDir, m.previousCursor = m.dir, m.cursor
	}
	m.choosing, m.locations, m.dir, m.cursor = true, false, dir, 0
	m.status = ""
	parent := filepath.Dir(dir)
	rows := []libraryRow{
		{action: useFolder, path: dir, label: uiText("Use this folder", "Usar esta pasta")},
		{action: createFolder, path: dir, label: uiText("+ New folder here", "+ Criar pasta aqui")},
		{action: showLocations, label: uiText("Places and drives", "Locais e discos")},
	}
	if parent != dir {
		rows = append(rows, libraryRow{action: upFolder, path: parent, label: uiText(".. Parent folder", ".. Subir uma pasta")})
	} else {
		// Never scan the entire system drive as a video library.
		rows = rows[1:]
	}
	var children []libraryRow
	for _, e := range entries {
		if e.IsDir() && (m.showHidden || !strings.HasPrefix(e.Name(), ".")) {
			children = append(children, libraryRow{path: filepath.Join(dir, e.Name()), label: e.Name() + "/"})
		}
	}
	slices.SortStableFunc(children, func(a, b libraryRow) int { return strings.Compare(strings.ToLower(a.label), strings.ToLower(b.label)) })
	m.folderList = slices.Concat(rows, children)
	m.rows = m.folderList
}

func folderError(err error) string {
	switch {
	case errors.Is(err, downloads.ErrChooseSubfolder):
		return uiText("Choose or create a subfolder on this drive.", "Escolha ou crie uma pasta neste disco.")
	case errors.Is(err, os.ErrNotExist):
		return uiText("Folder unavailable. Check the drive or press Tab.", "Pasta indisponível. Confira o disco ou pressione Tab.")
	case errors.Is(err, os.ErrPermission):
		return uiText("Permission denied. Choose another folder.", "Sem permissão. Escolha outra pasta.")
	default:
		return err.Error()
	}
}

func (m *downloadBrowser) toggleLocations() {
	m.status = ""
	if m.locations {
		m.locations, m.rows, m.cursor = false, m.folderList, m.folderCursor
		return
	}
	m.locations, m.folderCursor, m.cursor = true, m.cursor, 0
	m.rows = nil
	seen := map[string]bool{}
	add := func(label, path string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		m.rows = append(m.rows, libraryRow{label: label, path: path})
	}
	add(uiText("Home", "Pasta pessoal"), m.lib.Home)
	addExisting := func(label, dir string) {
		if info, err := os.Lstat(dir); err == nil && info.IsDir() {
			add(label, dir)
		}
	}
	addExisting(uiText("Default folder", "Pasta padrão"), m.lib.Default())
	addExisting(uiText("This session", "Nesta sessão"), m.lib.Override)
	for _, name := range []string{"Downloads", "Desktop", "Documents", "Videos", "Movies", "Área de Trabalho", "Documentos", "Vídeos"} {
		addExisting(name, filepath.Join(m.lib.Home, name))
	}
	for _, drive := range localDrives() {
		add(drive.label, drive.path)
	}
}

func (m *downloadBrowser) folderCommand(row libraryRow) tea.Cmd {
	switch row.action {
	case useFolder:
		m.confirm, m.pending = true, m.dir
	case createFolder:
		m.enteringPath = true
		return m.edit("")
	case upFolder:
		m.parent()
	case showLocations:
		m.toggleLocations()
	default:
		m.folders(row.path)
	}
	return nil
}

// Filtering touches only the current directory snapshot. Never re-read a
// disk on each keystroke, or let a folder query replace the video filter.
func (m *downloadBrowser) filterFolders() {
	query := foldForMatch(m.input.Value())
	m.rows = nil
	m.cursor = 0
	for _, row := range m.folderList {
		if row.action == openFolder && strings.Contains(foldForMatch(row.label), query) {
			m.rows = append(m.rows, row)
		}
	}
}

func (m *downloadBrowser) folderSearchKey(key string) bool {
	switch key {
	case "up":
		m.cursor = max(0, m.cursor-1)
	case "down":
		m.cursor = max(0, min(m.cursor+1, len(m.rows)-1))
	case "esc", "enter":
		if key == "enter" && len(m.rows) == 0 {
			return true
		}
		var target string
		if key == "enter" {
			target = m.rows[m.cursor].path
		}
		m.editing, m.rows, m.cursor = false, m.folderList, m.folderCursor
		if target != "" {
			m.folders(target)
		}
	default:
		return false
	}
	return true
}
