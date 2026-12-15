package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
)

var evangelionThemes = []string{"evangelion", "evangelion-unit01", "evangelion-unit02"}

func TestEvangelionThemesDrawHazardStripes(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	SetThemeIsDark(true)
	for _, name := range evangelionThemes {
		require.NoError(t, SetActiveTheme(name))
		assert.True(t, CurrentTheme().NERV, name)
		assert.True(t, ThemeIsDark(), name)
	}
	for _, name := range []string{"goanime", "dracula", "high-contrast"} {
		require.NoError(t, SetActiveTheme(name))
		assert.False(t, CurrentTheme().NERV, name)
	}
}

func TestPlainModeHasNoStripes(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	require.NoError(t, SetActiveTheme("evangelion"))
	SetPlain(true)
	t.Cleanup(func() { plainMu.Lock(); plainOverride = nil; plainMu.Unlock() })
	assert.False(t, CurrentTheme().NERV)
}

func TestAThemeBasedOnEvangelionKeepsTheStripes(t *testing.T) {
	fsys := themes.NewMemFS()
	fsys.Files[themeFile("mine")] = []byte(`{"base":"evangelion","colors":{"primary":"#00FFAA"}}`)
	useThemeFS(t, fsys)
	require.NoError(t, SetActiveTheme("mine"))
	assert.True(t, CurrentTheme().NERV)
}

func TestEvangelionHomeFitsEverySizeAndStaysQuiet(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	SetThemeIsDark(true)
	for _, name := range evangelionThemes {
		require.NoError(t, SetActiveTheme(name))
		for _, size := range [][2]int{{200, 60}, {100, 30}, {80, 24}, {40, 12}, {20, 8}} {
			m := newSearchHomeModel(SearchHomeOptions{})
			_, _ = m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			lines := strings.Split(m.View().Content, "\n")
			assert.LessOrEqual(t, len(lines), size[1], "%s %v", name, size)
			for _, l := range lines {
				assert.LessOrEqual(t, ansi.StringWidth(l), size[0], "%s %v", name, size)
			}
			assert.NotContains(t, screen(m), "╱", "%s %v: stripes are for failures", name, size)
		}
	}
}

func TestPickingEvangelionInTheTUIAddsTheControlRoomAtOnce(t *testing.T) {
	m, _ := homeWithThemes(t, 100, 30)
	assert.False(t, m.theme.NERV)
	send(m, "f3", "end") // "mine" is last; step back to the Evangelion units
	send(m, "up")
	require.Contains(t, ActiveThemeName(), "evangelion")
	assert.True(t, m.theme.NERV, "the layout follows the highlight while the themes screen is open")
	send(m, "esc")
	assert.False(t, m.theme.NERV)
	assert.NotContains(t, screen(m), "G O A N I M E")
}
