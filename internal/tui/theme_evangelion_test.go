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
		assert.True(t, CurrentTheme().Hazard, name)
		assert.True(t, ThemeIsDark(), name)
	}
	for _, name := range []string{"goanime", "dracula", "high-contrast"} {
		require.NoError(t, SetActiveTheme(name))
		assert.False(t, CurrentTheme().Hazard, name)
	}
}

func TestPlainModeHasNoStripes(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	require.NoError(t, SetActiveTheme("evangelion"))
	SetPlain(true)
	t.Cleanup(func() { plainMu.Lock(); plainOverride = nil; plainMu.Unlock() })
	assert.False(t, CurrentTheme().Hazard)
}

func TestAThemeBasedOnEvangelionKeepsTheStripes(t *testing.T) {
	fsys := themes.NewMemFS()
	fsys.Files[themeFile("mine")] = []byte(`{"base":"evangelion","colors":{"primary":"#00FFAA"}}`)
	useThemeFS(t, fsys)
	require.NoError(t, SetActiveTheme("mine"))
	assert.True(t, CurrentTheme().Hazard)
}

// ruleViolations is the contract of the line under the header.
func ruleViolations(rule func(*Shell, int) string) []string {
	var out []string
	plain := Shell{Theme: NewTheme(true)}
	striped := Shell{Theme: NewTheme(true)}
	striped.Theme.Hazard = true
	for _, w := range []int{1, 10, hazardMinWidth - 1, hazardMinWidth, 40, 80, 200} {
		for _, s := range []*Shell{&plain, &striped} {
			if got := ansi.StringWidth(rule(s, w)); got != w {
				out = append(out, "wrong width")
			}
		}
		if strings.Contains(rule(&plain, w), "╱") {
			out = append(out, "stripes on a plain theme")
		}
		has := strings.Contains(rule(&striped, w), "╱")
		if has != (w >= hazardMinWidth) {
			out = append(out, "stripes at the wrong widths")
		}
	}
	text := ansi.Strip(rule(&striped, 80))
	if !strings.HasPrefix(text, "╱") || !strings.HasSuffix(text, "╱") || !strings.Contains(text, "─") {
		out = append(out, "stripes must frame a rule")
	}
	if strings.Count(text, "╱") > 28 {
		out = append(out, "stripes crowd out the rule")
	}
	return out
}

func TestHeaderRule(t *testing.T) {
	assert.Empty(t, ruleViolations((*Shell).headerRule))
}

func TestHeaderRuleMeta(t *testing.T) {
	line := strings.Repeat
	mutants := map[string]func(*Shell, int) string{
		"never stripes":  func(_ *Shell, w int) string { return line("─", w) },
		"always stripes": func(_ *Shell, w int) string { return line("╱", w) },
		"one column short": func(s *Shell, w int) string {
			return ansi.Truncate(s.headerRule(w), w-1, "")
		},
		"stripes when narrow": func(s *Shell, w int) string {
			if s.Theme.Hazard && w >= 10 {
				return "╱" + line("─", w-2) + "╱"
			}
			return s.headerRule(w)
		},
		"stripes on one side": func(s *Shell, w int) string {
			if s.Theme.Hazard && w >= hazardMinWidth {
				return line("╱", 4) + line("─", w-4)
			}
			return s.headerRule(w)
		},
	}
	for name, fn := range mutants {
		assert.NotEmpty(t, ruleViolations(fn), "mutant not caught: "+name)
	}
}

func TestEvangelionHomeFitsEverySizeAndShowsStripes(t *testing.T) {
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
			assert.Equal(t, size[0] >= hazardMinWidth, strings.Contains(screen(m), "╱"), "%s %v", name, size)
		}
	}
}

func TestPickingEvangelionInTheTUIAddsTheStripesAtOnce(t *testing.T) {
	m, _ := homeWithThemes(t, 100, 30)
	assert.NotContains(t, screen(m), "╱")
	send(m, "f3", "end") // "mine" is last; step back to the Evangelion units
	send(m, "up")
	require.Contains(t, ActiveThemeName(), "evangelion")
	assert.Contains(t, screen(m), "╱", "shown while the themes screen is still open")
	send(m, "esc")
	assert.NotContains(t, screen(m), "╱")
}
