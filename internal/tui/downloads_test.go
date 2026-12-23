package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/alvarorichard/Goanime/v2/internal/downloads"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testLibrary(t *testing.T) *downloadBrowser {
	t.Helper()
	regPin(t, false)
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, home)
	}
	lib, err := downloads.Open("")
	require.NoError(t, err)
	for _, file := range []string{"anime/Show/Season 01/Episode 01.mp4", "movies/Café/Test.mkv"} {
		path := filepath.Join(lib.Standard, file)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte("data"), 0o600))
	}
	m := newDownloads(downloadHost{lib: lib})
	_, _ = m.Update(m.Init()())
	require.Len(t, m.rows, 2)
	return m
}

func TestDownloadsSearchAndFolders(t *testing.T) {
	m := testLibrary(t)
	regPress(m, "/", "type:cafe")
	require.Len(t, m.rows, 1)
	assert.Contains(t, m.rows[0].path, "Test.mkv")
	regPress(m, "esc")
	assert.Len(t, m.rows, 2)
	regPress(m, "tab", "o", "enter", "enter", "enter")
	require.Len(t, m.rows, 1)
	assert.Contains(t, m.rows[0].path, "Episode 01")
	regPress(m, "left")
	assert.Equal(t, "Show", filepath.Base(m.dir))
	regPress(m, "/", "type:missing", "enter", "enter")
	assert.Empty(t, m.rows)
	regPress(m, "esc", "esc", "esc", "esc")
	assert.Equal(t, 0, m.tab)
	assert.False(t, m.closed)
}

func TestDownloadsChooseCancelAndReset(t *testing.T) {
	m := testLibrary(t)
	regPress(m, "d", "n", "type:My Shows", "enter")
	require.True(t, m.confirm)
	assert.NoDirExists(t, m.pending)
	regPress(m, "esc")
	assert.Empty(t, m.lib.Saved)
	assert.True(t, m.editing)
	assert.Equal(t, "My Shows", m.input.Value())
	regPress(m, "enter", "enter")
	assert.Equal(t, filepath.Join(m.lib.Home, "My Shows"), m.lib.Saved)
	assert.DirExists(t, m.lib.Saved)
	regPress(m, "0", "enter")
	assert.Empty(t, m.lib.Saved)
	assert.DirExists(t, filepath.Join(m.lib.Home, "My Shows"))
}

func TestDownloadsNewDefaultPersistsAcrossSessions(t *testing.T) {
	m := testLibrary(t)
	t.Setenv("GOANIME_LANG", "pt-BR")
	m.lib.Override = filepath.Join(m.lib.Home, "Sessao")
	view := func() string { return ansi.Strip(m.View().Content) }
	assert.Contains(t, view(), "PASTA PADRÃO")
	assert.Contains(t, view(), "NESTA SESSÃO (-o)")
	assert.Contains(t, view(), "Nova pasta")
	regPress(m, "n", "enter")
	assert.False(t, m.confirm)
	assert.Contains(t, view(), "Digite o nome da pasta")
	_, _ = m.Update(tea.PasteMsg{Content: "~/Vídeos/Meu Anime"})
	assert.Empty(t, m.status)
	assert.Contains(t, view(), filepath.Join("~", "Vídeos", "Meu Anime"))
	regPress(m, "enter")
	want := filepath.Join(m.lib.Home, "Vídeos", "Meu Anime")
	require.Equal(t, want, m.pending)
	assert.NoDirExists(t, want)
	assert.Contains(t, view(), "Definir como pasta padrão?")
	regPress(m, "esc", "type:s", "enter")
	_, scan := m.Update(regKey("enter"))
	require.NotNil(t, scan)
	_, _ = m.Update(scan())
	want += "s"
	assert.DirExists(t, want)
	assert.Equal(t, m.lib.Override, m.lib.Destination())
	assert.Contains(t, view(), "próxima execução")
	assert.Contains(t, view(), "Meu Animes")
	reopened, err := downloads.Open("")
	require.NoError(t, err)
	assert.Equal(t, want, reopened.Destination())
	assert.Len(t, m.rows, 2)
}

func TestDownloadsSelectHighlightedFolderAndReturn(t *testing.T) {
	m := testLibrary(t)
	target := filepath.Join(m.lib.Home, "Series")
	require.NoError(t, os.Mkdir(target, 0o700))
	regPress(m, "tab", "down")
	original := m.rows[m.cursor].path
	regPress(m, "d", "end", "s")
	assert.Equal(t, target, m.pending)
	regPress(m, "esc", "enter")
	assert.Equal(t, target, m.dir)
	regPress(m, "enter")
	require.True(t, m.confirm)
	assert.Equal(t, target, m.pending)
	regPress(m, "esc", "n", "type:Anime", "enter")
	assert.Equal(t, filepath.Join(target, "Anime"), m.pending)
	regPress(m, "esc", "esc", "esc")
	assert.Equal(t, original, m.rows[m.cursor].path)
	assert.Empty(t, m.lib.Saved)
	regPress(m, "/", "type:cafe", "enter", "d", ".", "esc")
	assert.Equal(t, "cafe", m.filter)
	assert.Len(t, m.rows, 1)
	regPress(m, "d", "end", "s", "enter")
	assert.Equal(t, target, m.lib.Saved)
}

func TestDownloadsAccessibleLayouts(t *testing.T) {
	m := testLibrary(t)
	t.Setenv("GOANIME_LANG", "pt-BR")
	for _, plain := range []bool{false, true} {
		regPin(t, plain)
		for _, size := range []regSize{{110, 24}, {80, 20}, {42, 12}, {24, 8}} {
			_, _ = m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
			view := func() string { return regFrame(t, m.View().Content, size) }
			assert.Contains(t, view(), "Nova")
			assert.Contains(t, view(), "> ")
			if plain {
				assert.NotContains(t, view(), "│")
			}
			regPress(m, "d")
			assert.Contains(t, view(), "Usar esta pasta")
			regPress(m, "n", "type:Videos")
			assert.Contains(t, view(), "Videos")
			regPress(m, "enter")
			assert.Contains(t, view(), "salvar")
			assert.Contains(t, view(), "esc")
			regPress(m, "esc", "esc", "esc", "f1", "end")
			assert.Contains(t, view(), "downloads")
			regPress(m, "esc")
		}
	}
}

func TestDownloadsRejectOutsideHome(t *testing.T) {
	m := testLibrary(t)
	regPress(m, "n", "type:../Outside", "enter")
	assert.False(t, m.confirm)
	assert.NotEmpty(t, m.status)
	regPress(m, "esc")
	assert.Empty(t, m.lib.Saved)
}

func TestDownloadsFitsAndPreservesCaller(t *testing.T) {
	m := testLibrary(t)
	nervTheme(t)
	prev := localDownloads
	t.Cleanup(func() { localDownloads = prev })
	ConfigureDownloads(m.lib, nil)
	home := newSearchHomeModel(SearchHomeOptions{})
	regPress(home, "type:naru")
	_, cmd := home.Update(tea.KeyPressMsg{Code: tea.KeyF4})
	require.NotNil(t, cmd)
	_, _ = home.Update(cmd())
	require.NotNil(t, home.library)
	for _, size := range [][2]int{{110, 32}, {99, 24}, {80, 24}, {50, 12}, {24, 8}} {
		_, _ = home.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := ansi.Strip(home.View().Content)
		assert.LessOrEqual(t, widest(view), size[0])
		assert.LessOrEqual(t, len(strings.Split(view, "\n")), size[1])
		if size[0] >= 70 {
			assert.Contains(t, view, "DETAILS")
		}
	}
	regPress(home, "esc")
	assert.Nil(t, home.library)
	assert.Equal(t, "naru", home.input.Value())
	picker := newPickerModel(episodeItems(4), PickOptions{Episodes: &EpisodeList{Title: "Show"}, InitialIndex: 2})
	_, _ = picker.Update(tea.KeyPressMsg{Code: tea.KeyF4})
	require.NotNil(t, picker.library)
	regPress(picker, "esc", "enter")
	assert.Equal(t, 2, picker.selectedIndex)
}

// Issue #247: a folder saved while GOANIME_DOWNLOAD_DIR is set does not take
// its place, and the screen says so.
func TestDownloadsSaysTheVariableWins(t *testing.T) {
	m := testLibrary(t)
	m.lib.Env = filepath.Join(m.lib.Home, "Env")
	view := func() string { return ansi.Strip(m.View().Content) }
	assert.Contains(t, view(), filepath.Join("~", "Env"))
	regPress(m, "n", "type:Mine", "enter")
	assert.Contains(t, view(), "GOANIME_DOWNLOAD_DIR is set")
	_, scan := m.Update(regKey("enter"))
	require.NotNil(t, scan)
	_, _ = m.Update(scan())
	assert.Contains(t, view(), "GOANIME_DOWNLOAD_DIR still wins")
	assert.Contains(t, m.places(80, 20), "Saved folder")
	assert.Equal(t, m.lib.Env, m.lib.Destination())
}
