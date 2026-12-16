package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/alvarorichard/Goanime/v2/internal/themes"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestClassicHomeFitsEverySizeAndShowsStripes(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	SetThemeIsDark(true)
	for _, name := range classicThemes {
		require.NoError(t, SetActiveTheme(name))
		for _, size := range [][2]int{{200, 60}, {100, 30}, {80, 24}, {40, 12}, {20, 8}} {
			m := newSearchHomeModel(SearchHomeOptions{})
			_, _ = m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			lines := strings.Split(m.View().Content, "\n")
			assert.LessOrEqual(t, len(lines), size[1], "%s %v", name, size)
			for _, l := range lines {
				assert.LessOrEqual(t, ansi.StringWidth(l), size[0], "%s %v", name, size)
			}
			assert.Equal(t, size[0] >= classicNervRuleMinWidth, strings.Contains(screen(m), "╱"), "%s %v", name, size)
		}
	}
}
