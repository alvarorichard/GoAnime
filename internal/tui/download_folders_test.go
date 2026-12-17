package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/downloads"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadsExploreWithArrows(t *testing.T) {
	m := testLibrary(t)
	t.Setenv("GOANIME_LANG", "pt-BR")
	m.shell.Theme = nervTheme(t)
	m.shell.Resize(112, 26)
	view := func() string { return ansi.Strip(m.View().Content) }
	dir := filepath.Join(m.lib.Home, "Downloads")
	require.NoError(t, os.Mkdir(dir, 0o700))
	regPress(m, "d")
	assert.Contains(t, view(), "Criar pasta aqui")
	regPress(m, "down")
	assert.Contains(t, view(), "Digite um nome")
	regPress(m, "down")
	assert.Contains(t, view(), "discos conectados")
	regPress(m, "enter")
	require.True(t, m.locations)
	assert.Contains(t, view(), "LOCAIS E DISCOS")
	assert.Contains(t, view(), "Pasta pessoal")
	assert.Contains(t, view(), "Downloads")
	regPress(m, "esc")
	require.Equal(t, showLocations, m.rows[m.cursor].action)
	regPress(m, "down")
	assert.Contains(t, view(), "pasta acima")
	regPress(m, "down")
	assert.Contains(t, view(), "Downloads/")
	regPress(m, "right")
	require.Equal(t, dir, m.dir)
	regPress(m, "down", "down", "down", "enter")
	require.Equal(t, m.lib.Home, m.dir)
	assert.Equal(t, dir, m.rows[m.cursor].path)
	regPress(m, "enter", "down", "enter", "type:Animes 2027", "enter")
	target := filepath.Join(dir, "Animes 2027")
	require.Equal(t, target, m.pending)
	assert.NoDirExists(t, target)
	regPress(m, "esc", "esc")
	assert.Equal(t, dir, m.dir)
	assert.NoDirExists(t, target)
	regPress(m, "enter", "type:Animes 2027", "enter", "enter")
	require.DirExists(t, target)
	lib, err := downloads.Open("")
	require.NoError(t, err)
	assert.Equal(t, target, lib.Saved)
	assert.False(t, m.choosing)
}

func TestDownloadsFolderSearch(t *testing.T) {
	m := testLibrary(t)
	for _, name := range []string{"Vídeos", "Vídeos 2", "Fotos", ".videos ocultos"} {
		require.NoError(t, os.Mkdir(filepath.Join(m.lib.Home, name), 0o700))
	}
	view := func() string { return ansi.Strip(m.View().Content) }
	regPress(m, "/", "type:cafe", "enter", "d", "end", "/", "type:videos")
	require.Len(t, m.rows, 2)
	assert.Contains(t, view(), "Vídeos")
	assert.NotContains(t, view(), "Fotos")
	regPress(m, "down", "up", "down")
	want := m.rows[m.cursor].path
	regPress(m, "enter")
	assert.Equal(t, want, m.dir)
	regPress(m, "/", "type:missing", "down", "enter")
	assert.True(t, m.editing)
	assert.Contains(t, view(), "No matching folder")
	regPress(m, "esc", "left")
	assert.Equal(t, want, m.rows[m.cursor].path)
	regPress(m, "tab", "tab")
	assert.Equal(t, want, m.rows[m.cursor].path)
	regPress(m, "esc")
	assert.Equal(t, "cafe", m.filter)
	require.Len(t, m.rows, 1)
	assert.Contains(t, m.rows[0].path, "Test.mkv")
}

func TestDownloadsOutsideHomeCascade(t *testing.T) {
	m := testLibrary(t)
	external, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	// Both temporary directories share a parent. Reach the sibling via
	// the browser as a user would, without typing an absolute path.
	regPress(m, "d", "left")
	require.Equal(t, filepath.Base(m.lib.Home), filepath.Base(m.rows[m.cursor].path))
	regPress(m, "/", "type:"+filepath.Base(external), "enter")
	require.Equal(t, external, m.dir)
	regPress(m, "down", "enter", "type:Shows", "enter")
	target := filepath.Join(external, "Shows")
	require.Equal(t, target, m.pending)
	assert.NoDirExists(t, target)
	_, scan := m.Update(regKey("enter"))
	require.NotNil(t, scan)
	file := filepath.Join(target, "Offline.mp4")
	require.NoError(t, os.WriteFile(file, []byte("data"), 0o600))
	_, _ = m.Update(scan())
	assert.Len(t, m.rows, 3)
	regPress(m, "d", "tab", "down", "enter")
	assert.Equal(t, target, m.dir)
	regPress(m, "s")
	assert.Equal(t, target, m.pending)
	regPress(m, "esc", "esc", "0", "enter")
	assert.Empty(t, m.lib.Saved)
	assert.FileExists(t, file)
}

func TestDownloadsPlacesAndCompactFolders(t *testing.T) {
	m := testLibrary(t)
	m.rows = nil
	assert.Contains(t, ansi.Strip(m.View().Content), "browse")
	regPress(m, "enter")
	require.True(t, m.choosing)
	for _, plain := range []bool{true, false} {
		regPin(t, plain)
		for _, size := range []regSize{{24, 8}, {50, 14}, {100, 24}} {
			m.shell.Resize(size.w, size.h)
			regPress(m, "tab")
			assert.Contains(t, regFrame(t, m.View().Content, size), "PLACES")
			regPress(m, "left")
			frame := regFrame(t, m.View().Content, size)
			assert.Contains(t, frame, "Use this folder")
			assert.Contains(t, frame, "New folder here")
		}
	}
	root := filepath.VolumeName(m.lib.Home) + string(filepath.Separator)
	m.folders(root)
	require.Equal(t, root, m.dir)
	assert.Equal(t, createFolder, m.rows[0].action)
	regPress(m, "left")
	assert.True(t, m.locations)
	regPress(m, "s")
	assert.Equal(t, m.lib.Home, m.dir)
	assert.Contains(t, folderError(os.ErrPermission), "Permission")
	assert.Contains(t, folderError(downloads.ErrChooseSubfolder), "subfolder")
}

func TestDownloadsUnavailableFolder(t *testing.T) {
	m := testLibrary(t)
	target := filepath.Join(m.lib.Home, "Downloads")
	require.NoError(t, os.Mkdir(target, 0o700))
	m.lib.Override = target
	regPress(m, "d", "tab")
	var occurrences int
	for _, row := range m.rows {
		if row.path == target {
			occurrences++
		}
	}
	assert.Equal(t, 1, occurrences)
	regPress(m, "tab", "end", "s")
	require.Equal(t, target, m.pending)
	require.NoError(t, os.Rename(target, target+"-moved"))
	regPress(m, "enter")
	assert.True(t, m.confirm)
	assert.Contains(t, m.status, "Folder unavailable")
	assert.NoDirExists(t, target)
	assert.Empty(t, m.lib.Saved)
	regPress(m, "esc", "r", "end")
	assert.Equal(t, target+"-moved", m.rows[m.cursor].path)
}
