package tui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
)

// homeWithThemes is a home screen over an in-memory themes folder, in a dark
// terminal, on the default theme.
func homeWithThemes(t *testing.T, w, h int) (*searchHomeModel, *themes.MemFS) {
	t.Helper()
	fsys := themes.NewMemFS()
	fsys.Files[themeFile("mine")] = customThemeJSON("mine", "#FF0066")
	useThemeFS(t, fsys)
	SetThemeIsDark(true)
	require.NoError(t, SetActiveTheme("goanime"))
	m := newSearchHomeModel(SearchHomeOptions{})
	_, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m, fsys
}

func send(m *searchHomeModel, keys ...string) (cmd tea.Cmd) {
	for _, k := range keys {
		_, cmd = m.Update(keyMsg(k))
	}
	return cmd
}

func accentOf(m *searchHomeModel) string {
	r, g, b, _ := m.theme.Selected.GetBackground().RGBA()
	return hex2(r) + hex2(g) + hex2(b)
}

func hex2(v uint32) string {
	const digits = "0123456789ABCDEF"
	v >>= 8
	return string([]byte{digits[v>>4], digits[v&15]})
}

func TestF3AndCtrlTOpenTheThemesScreen(t *testing.T) {
	for _, key := range []string{"f3", "ctrl+t"} {
		m, _ := homeWithThemes(t, 100, 30)
		require.Nil(t, m.themes)
		send(m, key)
		require.NotNil(t, m.themes, key)
		view := ansi.Strip(screen(m))
		assert.Contains(t, view, "THEMES", key)
		assert.Contains(t, view, "goanime", key)
		assert.Contains(t, view, "mine", key)
		footer := strings.Join(strings.Fields(view), " ")
		assert.Contains(t, footer, "enter keep", key, "the footer names the keys")
		assert.Contains(t, footer, "esc cancel", key)
	}
}

func TestMovingThroughThemesRecolorsTheWholeScreenAtOnce(t *testing.T) {
	m, _ := homeWithThemes(t, 100, 30)
	assert.Equal(t, "A3001F", accentOf(m))
	promptBefore := m.input.Styles().Focused.Prompt.GetForeground()
	headerBefore := m.shell.Theme.Header.GetBackground()

	send(m, "f3")
	// goanime, high-contrast, dracula: two steps down is dracula.
	send(m, "down", "down")
	assert.Equal(t, "dracula", ActiveThemeName())
	assert.Equal(t, "BD93F9", accentOf(m), "the cursor row uses dracula's accent")
	assert.NotEqual(t, headerBefore, m.shell.Theme.Header.GetBackground(), "the header follows")
	assert.NotEqual(t, promptBefore, m.input.Styles().Focused.Prompt.GetForeground(), "so does the search box")
	assert.Equal(t, m.theme.Primary.GetForeground(), m.input.Styles().Focused.Prompt.GetForeground())
	assert.Equal(t, &m.theme, m.themes.theme, "the open screen draws with the same styles")

	// The rendered frame carries the new color, with the screen still open.
	assert.Contains(t, m.View().Content, "189;147;249", "dracula's accent as a 24-bit color code")
}

func TestEscapeOnTheThemesScreenRestoresEveryColor(t *testing.T) {
	m, _ := homeWithThemes(t, 100, 30)
	headerBefore := m.shell.Theme.Header.GetBackground()
	promptBefore := m.input.Styles().Focused.Prompt.GetForeground()
	frameBefore := screen(m)

	send(m, "f3", "down", "down", "down")
	require.NotEqual(t, "goanime", ActiveThemeName())
	send(m, "esc")

	assert.Nil(t, m.themes)
	assert.Equal(t, "goanime", ActiveThemeName())
	assert.Equal(t, headerBefore, m.shell.Theme.Header.GetBackground())
	assert.Equal(t, promptBefore, m.input.Styles().Focused.Prompt.GetForeground())
	assert.Equal(t, frameBefore, screen(m), "the home screen is exactly as it was")
}

func TestEnterOnTheThemesScreenKeepsAndSavesTheTheme(t *testing.T) {
	m, fsys := homeWithThemes(t, 100, 30)
	send(m, "f3", "down", "down", "enter")

	assert.Nil(t, m.themes)
	assert.Equal(t, "dracula", ActiveThemeName())
	assert.Equal(t, "BD93F9", accentOf(m), "the home screen stays in the new theme")
	assert.Contains(t, ansi.Strip(screen(m)), "Theme dracula saved")
	assert.Contains(t, string(fsys.Files[filepath.Join("cfg", "goanime", "theme.json")]), `"theme":"dracula"`)

	// The next time the screen opens, the highlight starts on the saved theme.
	send(m, "f3")
	assert.Equal(t, "dracula", m.themes.rows[m.themes.cursor].Name)
}

func TestEnterWhenTheSaveFailsKeepsTheThemeForTheSession(t *testing.T) {
	m, fsys := homeWithThemes(t, 100, 30)
	fsys.WriteErr[filepath.Join("cfg", "goanime", "theme.json")] = assertErr("read-only")
	send(m, "f3", "down", "enter")
	assert.Equal(t, "high-contrast", ActiveThemeName())
	assert.Contains(t, ansi.Strip(screen(m)), "high-contrast is on for this session")
}

type assertErr string

func (e assertErr) Error() string { return string(e) }

func TestCtrlCOnTheThemesScreenRestoresTheThemeAndQuits(t *testing.T) {
	m, _ := homeWithThemes(t, 100, 30)
	send(m, "f3", "down", "down")
	cmd := send(m, "ctrl+c")
	assert.True(t, regIsQuit(cmd))
	assert.ErrorIs(t, m.err, ErrSearchHomeCancelled)
	assert.Equal(t, "goanime", ActiveThemeName(), "quitting does not leave a half-chosen theme")
}

func TestOtherScreenKeysAreBlockedWhileThemesAreOpen(t *testing.T) {
	m, _ := homeWithThemes(t, 100, 30)
	send(m, "f3", "f2")
	assert.Equal(t, languageUnset, m.language, "the language menu does not open on top")
	assert.NotNil(t, m.themes)

	before := m.input.Value()
	send(m, "a", "b")
	assert.Equal(t, before, m.input.Value(), "typing does not reach the search box")
	send(m, "tab")
	assert.Equal(t, 0, m.scopeIdx, "nor change the scope")
}

func TestHelpExplainsTheThemeKeys(t *testing.T) {
	m, _ := homeWithThemes(t, 100, 40)
	send(m, "f1")
	view := ansi.Strip(screen(m))
	assert.Contains(t, view, "f3 ctrl+t")
	assert.Contains(t, view, "choose a theme")
	send(m, "esc")

	send(m, "f3", "f1")
	view = ansi.Strip(screen(m))
	assert.Contains(t, view, "KEYS - THEMES", "help inside the screen lists its own keys")
	assert.Contains(t, view, "preview")
}

func TestThemesScreenIsResponsiveInsideTheHome(t *testing.T) {
	for _, size := range [][2]int{{200, 60}, {100, 30}, {80, 24}, {60, 16}, {40, 12}, {30, 8}} {
		m, _ := homeWithThemes(t, size[0], size[1])
		send(m, "f3", "down")
		view := screen(m)
		lines := strings.Split(view, "\n")
		assert.LessOrEqual(t, len(lines), size[1], "%dx%d height", size[0], size[1])
		for _, line := range lines {
			assert.LessOrEqual(t, ansi.StringWidth(line), size[0], "%dx%d: %q", size[0], size[1], line)
		}
		assert.Contains(t, ansi.Strip(view), "high-contrast"[:min(len("high-contrast"), max(size[0]-6, 4))], "%dx%d", size[0], size[1])
	}
}

func TestThemeChangeAlsoRestylesTheListNameBox(t *testing.T) {
	fsys := themes.NewMemFS()
	useThemeFS(t, fsys)
	SetThemeIsDark(true)
	require.NoError(t, SetActiveTheme("goanime"))
	f := newHomeListsFake()
	m := newSearchHomeModel(SearchHomeOptions{Lists: f, Favorites: slices.Clone(f.works[FavoritesListID])})
	require.NotNil(t, m.lists)
	before := m.lists.name.Styles().Focused.Prompt.GetForeground()
	send(m, "f3", "down", "down")
	assert.NotEqual(t, before, m.lists.name.Styles().Focused.Prompt.GetForeground())
	assert.Equal(t, m.theme.Primary.GetForeground(), m.lists.name.Styles().Focused.Prompt.GetForeground())
}

func TestHomeInputStylesFollowTheTheme(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	SetThemeIsDark(true)
	th := NewTheme(true)
	got := homeInputStyles(&th)
	assert.Equal(t, th.Text.GetForeground(), got.Focused.Text.GetForeground())
	assert.Equal(t, th.Muted.GetForeground(), got.Focused.Placeholder.GetForeground())
	assert.Equal(t, th.Primary.GetForeground(), got.Focused.Prompt.GetForeground())
	assert.Equal(t, got.Focused, got.Blurred)
	assert.Equal(t, tea.CursorBlock, got.Cursor.Shape)
}

func TestHomeListsRestyle(t *testing.T) {
	h := &homeLists{name: textinput.New()}
	th := NewTheme(true)
	styles := homeInputStyles(&th)
	h.restyle(&styles)
	assert.Equal(t, styles.Focused.Prompt.GetForeground(), h.name.Styles().Focused.Prompt.GetForeground())
}

func TestOpeningThemesDropsTheSuggestions(t *testing.T) {
	m, _ := homeWithThemes(t, 100, 30)
	m.suggestions = []HomeSuggestion{{Title: "Frieren"}}
	send(m, "f3")
	assert.Empty(t, m.suggestions)
}

func TestThemesStayAfterTheScreenClosesForEveryNewScreen(t *testing.T) {
	m, _ := homeWithThemes(t, 100, 30)
	send(m, "f3", "down", "down", "enter")
	// A screen built later (results, episodes...) starts from CurrentTheme.
	assert.Equal(t, "BD93F9", strings.ToUpper(strings.TrimPrefix(colorHex(CurrentTheme().Selected.GetBackground()), "#")))
}

func colorHex(c interface{ RGBA() (r, g, b, a uint32) }) string {
	r, g, b, _ := c.RGBA()
	return "#" + hex2(r) + hex2(g) + hex2(b)
}
