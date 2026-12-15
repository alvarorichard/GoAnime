package tui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/alvarorichard/Goanime/v2/internal/downloads"
	"github.com/alvarorichard/Goanime/v2/internal/util/leakcheck"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadsPlaybackCascade(t *testing.T) {
	m := testLibrary(t)
	wanted := m.rows[0].path
	var played []string
	fail := errors.New("missing mpv")
	m.play = func(path string) (*exec.Cmd, error) {
		played = append(played, path)
		if fail != nil {
			return nil, fail
		}
		return &exec.Cmd{Path: "mock-mpv"}, nil
	}
	regPress(m, "enter")
	assert.Equal(t, "missing mpv", m.status)
	fail = nil
	_, cmd := m.Update(regKey("enter"))
	require.NotNil(t, cmd)
	assert.NotNil(t, cmd())
	_, _ = m.Update(playbackResult(errors.New("playback stopped")))
	assert.Equal(t, "playback stopped", m.status)
	require.NoError(t, os.Remove(wanted))
	regPress(m, "enter")
	assert.Contains(t, m.status, "unavailable")
	m.rows[0].path = filepath.Join(filepath.Dir(m.lib.Home), "outside.mp4")
	regPress(m, "enter")
	assert.Contains(t, m.status, "inside")
	assert.Equal(t, []string{wanted, wanted}, played)
	assert.True(t, regPress(m, "q"))
	assert.True(t, regPress(m, "ctrl+c"))
}

func TestDownloadsOverlayCascade(t *testing.T) {
	m := testLibrary(t)
	host, tty, runner := localDownloads, downloadsInteractive, runDownloads
	t.Cleanup(func() { localDownloads, downloadsInteractive, runDownloads = host, tty, runner })
	ConfigureDownloads(m.lib, nil)
	downloadsInteractive = func() bool { return false }
	require.Error(t, BrowseDownloads())
	downloadsInteractive = func() bool { return true }
	failure := errors.New("renderer failed")
	runDownloads = func(model tea.Model) (tea.Model, error) {
		require.Same(t, m.lib, model.(*downloadBrowser).lib)
		return model, failure
	}
	require.ErrorIs(t, BrowseDownloads(), failure)
	home := newSearchHomeModel(SearchHomeOptions{})
	assert.Contains(t, ansi.Strip(home.View().Content), "downloads")
	regPress(home, "f1")
	assert.Contains(t, ansi.Strip(home.View().Content), "ctrl+o")
	regPress(home, "esc")
	p := newPickerModel(episodeItems(3), PickOptions{Episodes: &EpisodeList{Title: "Series"}, Actions: []PickAction{{Key: "d", Label: "Download"}}})
	assert.Contains(t, p.hints(), libraryHint())
	assert.NotEmpty(t, p.helpExtra()["DOWNLOAD"])
	_, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyF4})
	require.NotNil(t, cmd)
	assert.Contains(t, ansi.Strip(p.View().Content), "DEFAULT FOLDER")
	_, _ = p.Update(struct{}{})
	regPress(p, "n", "left")
	_, _ = p.Update(tea.PasteMsg{Content: "~/My Shows"})
	regPress(p, "enter")
	require.Equal(t, filepath.Join(m.lib.Home, "My Shows"), p.library.pending)
	_, _ = p.Update(cmd())
	assert.True(t, p.library.confirm)
	regPress(p, "ctrl+c")
	assert.Nil(t, p.library)
	assert.Empty(t, m.lib.Saved)
}

func TestDownloadsRefreshGeneration(t *testing.T) {
	m := testLibrary(t)
	_, refresh := m.Update(regKey("r"))
	require.NotNil(t, refresh)
	_, again := m.Update(regKey("r"))
	assert.Nil(t, again)
	old := refresh()
	next := m.Init()
	_, _ = m.Update(old)
	assert.True(t, m.loading)
	_, _ = m.Update(libraryScan{owner: &downloadBrowser{}, generation: m.generation})
	assert.True(t, m.loading)
	msg := next().(libraryScan)
	msg.err = os.ErrPermission
	_, _ = m.Update(msg)
	assert.False(t, m.loading)
	assert.Equal(t, os.ErrPermission.Error(), m.status)
	require.Len(t, m.rows, 2)
}

func TestDownloadsNavigationAndSort(t *testing.T) {
	m := testLibrary(t)
	m.lib.Saved = filepath.Join(m.lib.Home, "saved")
	m.lib.Override = filepath.Join(m.lib.Home, "session")
	m.files = nil
	for i, name := range []string{"b.mkv", "folder/3.mp4", "a.mp4", "folder/1.mp4", "folder/2.mp4", "folder/4.mp4", "folder/5.mp4"} {
		m.files = append(m.files, downloads.Video{Path: filepath.Join(m.lib.Standard, name), Size: int64(i + 1)})
	}
	m.rebuild()
	view := func() string { return ansi.Strip(m.View().Content) }
	_, _ = m.Update(tea.WindowSizeMsg{Width: 122, Height: 30})
	assert.Contains(t, view(), "Original")
	assert.Contains(t, view(), "This run (-o)")
	regPress(m, "left", "pgdown")
	assert.Equal(t, 6, m.cursor)
	regPress(m, "up")
	assert.Equal(t, 5, m.cursor)
	regPress(m, "pgup")
	assert.Zero(t, m.cursor)
	regPress(m, "o")
	assert.Equal(t, "1.mp4", filepath.Base(m.rows[0].path))
	regPress(m, "o")
	assert.Equal(t, int64(7), m.rows[0].size)
	regPress(m, "o", "tab")
	require.Len(t, m.rows, 3)
	assert.Equal(t, 5, m.rows[0].count)
	assert.Equal(t, int64(24), m.rows[0].size)
	assert.Contains(t, view(), "5 videos")
	assert.Contains(t, view(), "3.mp4")
	assert.NotContains(t, view(), "5.mp4")
	regPress(m, "i")
	assert.Contains(t, view(), "folder")
	assert.Equal(t, m.lib.Standard, m.prettyPath(m.lib.Standard))
	regPress(m, "esc")
	m.files[0], m.files[1] = m.files[1], m.files[0]
	m.rebuild()
	assert.Equal(t, 5, m.rows[0].count)
	regPress(m, "end", "home", "left")
	assert.False(t, m.details)
	assert.Zero(t, m.tab)
	regPress(m, "?", "down", "up", "pgdown", "pgup", "end", "home")
	assert.Zero(t, m.scroll)
	regPress(m, "esc", "d", ".", "r")
	assert.Contains(t, view(), "Hide dot folders")
	regPress(m, "d", "d", "left")
	// Left now goes above Home rather than closing the picker.
	require.True(t, m.choosing)
	parent, err := filepath.EvalSymlinks(filepath.Dir(m.lib.Home))
	require.NoError(t, err)
	assert.Equal(t, parent, m.dir)
	regPress(m, "tab", "enter")
	assert.Equal(t, m.lib.Home, m.dir)
	m.folders(filepath.Join(parent, "missing-drive"))
	assert.NotEmpty(t, m.status)
	assert.Equal(t, m.lib.Home, m.dir)
	m.folders(filepath.Join(m.lib.Home, "nonexistent"))
	assert.Contains(t, m.status, "Folder unavailable")
}

func TestDownloadsEmptyFilteredAndLongNames(t *testing.T) {
	m := testLibrary(t)
	view := func() string { return ansi.Strip(m.View().Content) }
	regPress(m, "/", "type:cafe")
	assert.Contains(t, view(), "1 video")
	regPress(m, "enter")
	assert.Contains(t, view(), "/ cafe")
	regPress(m, "esc", "/", "type:missing")
	assert.Contains(t, view(), "No matches")
	regPress(m, "esc")
	m.rows = nil
	assert.Contains(t, view(), "No downloaded videos")
	m.loading = true
	assert.Contains(t, view(), "Reading files")
	m.loading = false
	m.files = []downloads.Video{{Path: filepath.Join(m.lib.Home, strings.Repeat("Long", 30)+"S01E04.mp4")}}
	m.rebuild()
	assert.Contains(t, view(), "S01E04.mp4")
	_, _ = m.Update(tea.WindowSizeMsg{Width: 24, Height: 13})
	assert.Contains(t, view(), "> ")
	assert.Equal(t, "ab", shortPath("abcdef", 2))
	assert.Equal(t, "other", m.prettyPath("other"))
}

func TestDownloadsConfirmFailureAndRetry(t *testing.T) {
	m := testLibrary(t)
	m.shell.Theme = nervTheme(t)
	view := func() string { return ansi.Strip(m.View().Content) }
	regPress(m, "n", "type:"+filepath.Join(m.lib.Home, "New"), "enter")
	require.True(t, m.confirm)
	require.NoError(t, os.WriteFile(m.pending, []byte("occupied"), 0o600))
	regPress(m, "enter")
	assert.Contains(t, view(), "Could not save")
	require.True(t, m.confirm)
	assert.Empty(t, m.lib.Saved)
	regPress(m, "esc", "esc", "0")
	assert.Contains(t, view(), "Restore original folders?")
	regPress(m, "esc")
	m.confirm, m.pending = true, "bad\npath"
	assert.Contains(t, view(), "bad path")
}

func TestNERVTerminalCascade(t *testing.T) {
	baseline := leakcheck.Count(t)
	t.Cleanup(func() { leakcheck.AssertNoNewLeaks(t, baseline) })
	old, ansiOK, size, interactive := nervStdout, nervANSI, nervSize, nervInteractive
	t.Cleanup(func() { nervStdout, nervANSI, nervSize, nervInteractive = old, ansiOK, size, interactive })
	regPin(t, false)
	nervStdout = func() bool { return false }
	assert.False(t, PrintSeriesBriefing("Show", "source", "SUB", 500, false))
	assert.False(t, PrintNERVStatus("NERV", "test"))
	nervStdout = func() bool { return true }
	nervANSI = func(*os.File) bool { return true }
	nervTheme(t)
	SetPlain(true)
	assert.False(t, PrintNERVStatus("NERV", "test"))
	SetPlain(false)
	nervSize = func(int) (int, int, error) { return 0, 0, os.ErrInvalid }
	_, width, ok := inlineNERV()
	require.True(t, ok)
	assert.Equal(t, 80, width)
	nervSize = func(int) (int, int, error) { return 200, 24, nil }
	_, width, _ = inlineNERV()
	assert.Equal(t, 112, width)
	out, err := os.CreateTemp(t.TempDir(), "briefing")
	require.NoError(t, err)
	prev := os.Stdout
	os.Stdout = out
	defer func() { os.Stdout = prev }()
	assert.True(t, PrintSeriesBriefing("Test", "source", "SUB", 500, false))
	assert.True(t, PrintNERVStatus("MAGI", "A  B\n\x1b[2Jtest"))
	nervInteractive = func() bool { return true }
	t.Setenv(NoAnimationEnv, "0")
	work := 0
	RunNERVWait("probe", func() { time.Sleep(3 * animInterval); work++ })
	t.Setenv(NoAnimationEnv, "1")
	RunNERVWait("probe", func() { work++ })
	assert.Equal(t, 2, work)
	os.Stdout = prev
	require.NoError(t, out.Close())
	data, err := os.ReadFile(out.Name())
	require.NoError(t, err)
	assert.Contains(t, ansi.Strip(string(data)), "500 EPISODES")
	assert.Contains(t, ansi.Strip(string(data)), "A  B test")
	theme := CurrentTheme()
	assert.Contains(t, ansi.Strip(seriesBriefing(&theme, "Test", "", "", 123456789, false, 44)), "123456789 EPISODES")
}
