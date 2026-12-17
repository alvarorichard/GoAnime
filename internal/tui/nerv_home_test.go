package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func commandModel(t *testing.T, w, h, rows int) *searchHomeModel {
	t.Helper()
	nervTheme(t)
	var cont []HomeContinueEntry
	for i := range rows {
		cont = append(cont, HomeContinueEntry{Key: fmt.Sprint(i), AnimeTitle: fmt.Sprintf("Show %02d", i), EpisodeNum: 19, Position: 724, Duration: 1440})
	}
	m := newSearchHomeModel(SearchHomeOptions{Continue: cont, Recent: []HomeRecentSearch{{Query: "bocchi"}}})
	_, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

// consoleViolations is the contract of the command center at any size: it
// fits, and the highlighted row is always on screen.
func consoleViolations(t *testing.T, draw func(*searchHomeModel) string) []string {
	var out []string
	for _, size := range [][2]int{{64, 24}, {80, 24}, {104, 30}, {130, 40}, {200, 60}} {
		m := commandModel(t, size[0], size[1], 9)
		for step := range 11 {
			view := ansi.Strip(draw(m))
			if len(strings.Split(view, "\n")) > size[1] {
				out = append(out, "too tall")
			}
			if widest(view) > size[0] {
				out = append(out, "too wide")
			}
			if step >= 1 && step <= 9 && !strings.Contains(view, fmt.Sprintf("Show %02d", step-1)) {
				out = append(out, "the highlighted row left the screen")
			}
			send(m, "down")
		}
	}
	return out
}

func viewContent(m *searchHomeModel) string { return m.View().Content }

func TestCommandCenterFitsAndFollowsTheCursor(t *testing.T) {
	assert.Empty(t, consoleViolations(t, viewContent))
}

func TestCommandCenterMeta(t *testing.T) {
	assert.NotEmpty(t, consoleViolations(t, func(m *searchHomeModel) string { return m.View().Content + strings.Repeat("\nx", 80) }))
	assert.NotEmpty(t, consoleViolations(t, func(m *searchHomeModel) string { return m.View().Content + strings.Repeat("x", 300) }))
	assert.NotEmpty(t, consoleViolations(t, func(m *searchHomeModel) string {
		return strings.ReplaceAll(m.View().Content, "Show 0", "")
	}))
}

func TestCommandCenterTiers(t *testing.T) {
	full := ansi.Strip(commandModel(t, 130, 44, 2).View().Content)
	for _, want := range []string{"╱", "╲", "CONTINUE", "FAVORITES", "RECENT", "SEARCH"} {
		assert.Contains(t, full, want)
	}
	for _, ornament := range []string{"SEELE", "SYNC GRAPH", "MAGI", "SORTIE LOG", "SPECIAL AGENCY", "CENTRAL DOGMA", "╱╱"} {
		assert.NotContains(t, full, ornament, "the home is quiet")
	}
	assert.Contains(t, ansi.Strip(commandModel(t, 130, 44, 0).View().Content), "CLOCK", "nothing to count down")
	single := ansi.Strip(commandModel(t, 80, 24, 2).View().Content)
	assert.Contains(t, single, "CONTINUE")
	assert.NotContains(t, single, "CLOCK", "no second column")
	assert.NotContains(t, single, "╱", "no room for the emblem")
	small := ansi.Strip(commandModel(t, 50, 16, 2).View().Content)
	assert.NotContains(t, small, "FAVORITES · ARCHIVE")
	assert.Contains(t, small, "CONTINUE")
}

func TestCommandCenterCountsDownTheHighlightedEpisode(t *testing.T) {
	wide := commandModel(t, 130, 44, 2)
	send(wide, "down")
	view := ansi.Strip(wide.View().Content)
	assert.Contains(t, view, "TIME REMAINING")
	assert.Contains(t, view, episodeCard(19))
	assert.NotContains(t, view, "STANDBY")

	narrow := commandModel(t, 80, 30, 2)
	send(narrow, "down")
	assert.Contains(t, ansi.Strip(narrow.View().Content), "11:56  TIME REMAINING")
}

func TestOtherThemesAndTheFavoritesTabKeepTheStandardHome(t *testing.T) {
	m := commandModel(t, 130, 44, 2)
	assert.True(t, m.commandHome(100, 30))
	send(m, "tab", "tab", "tab", "tab")
	require.True(t, m.onFavorites())
	assert.False(t, m.commandHome(100, 30))
	require.NoError(t, SetActiveTheme("goanime"))
	m = newSearchHomeModel(SearchHomeOptions{})
	assert.False(t, m.commandHome(100, 30))
}

func TestCommandColumns(t *testing.T) {
	c, b := commandColumns(nervBoardMinWidth - 1)
	assert.Equal(t, nervBoardMinWidth-1, c)
	assert.Zero(t, b)
	c, b = commandColumns(120)
	assert.Equal(t, 120, c+b+2)
}

func TestClockPanelFits(t *testing.T) {
	theme := nervTheme(t)
	now := time.Date(2026, 1, 1, 21, 7, 0, 0, time.UTC)
	clock := ansi.Strip(strings.Join(nervClockPanel(&theme, now, nervBoardWidth, 0), "\n"))
	assert.Contains(t, clock, strings.TrimRight(bigClock("21:07")[0], " "))
	assert.Equal(t, nervBoardWidth, widest(clock))
}

// cardViolations is the contract of the title-card numbering.
func cardViolations(card func(int) string) []string {
	var out []string
	for n, want := range map[int]string{
		1: "第一話", 2: "第二話", 4: "第四話", 7: "第七話", 10: "第十話", 11: "第十一話", 19: "第十九話",
		20: "第二十話", 26: "第二十六話", 100: "第百話", 115: "第百十五話", 999: "第九百九十九話",
		0: "", -1: "", 1000: "",
	} {
		if card(n) != want {
			out = append(out, fmt.Sprintf("%d: %q", n, card(n)))
		}
	}
	return out
}

func TestEpisodeCard(t *testing.T) {
	assert.Empty(t, cardViolations(episodeCard))
}

func TestEpisodeCardMeta(t *testing.T) {
	assert.NotEmpty(t, cardViolations(func(n int) string { return fmt.Sprintf("第%d話", n) }))
	assert.NotEmpty(t, cardViolations(func(n int) string { return episodeCard(n % 100) }))
}

// heroViolations is the contract of the home's emblem: a fixed height, never
// wider than the terminal, drawn with rings only (the header already names the
// program, so no letters) and with a blank row above it.
func heroViolations(draw func(*Theme, int) []string, theme *Theme) []string {
	var out []string
	for _, width := range []int{4, 20, 80, 200} {
		rows := draw(theme, width)
		if len(rows) != nervHeroRows {
			out = append(out, "wrong height")
			continue
		}
		for _, row := range rows {
			if ansi.StringWidth(row) > width {
				out = append(out, "too wide")
			}
			if strings.ContainsAny(ansi.Strip(row), "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
				out = append(out, "the emblem spells the name again")
			}
		}
		if strings.TrimSpace(ansi.Strip(rows[0])) != "" {
			out = append(out, "no air above the emblem")
		}
	}
	wide := ansi.Strip(strings.Join(draw(theme, 200), "\n"))
	for _, part := range []string{"╱", "╲", "│", "─"} {
		if !strings.Contains(wide, part) {
			out = append(out, "no "+part+" in the rings")
		}
	}
	return out
}

func TestNERVHero(t *testing.T) {
	theme := nervTheme(t)
	assert.Empty(t, heroViolations(nervHero, &theme))
}

func TestNERVHeroMeta(t *testing.T) {
	theme := nervTheme(t)
	assert.NotEmpty(t, heroViolations(func(th *Theme, w int) []string { return nervHero(th, w)[1:] }, &theme), "short")
	assert.NotEmpty(t, heroViolations(func(th *Theme, w int) []string { return nervHero(th, w+9) }, &theme), "too wide")
	assert.NotEmpty(t, heroViolations(func(th *Theme, w int) []string {
		rows := nervHero(th, w)
		rows[2] = th.Primary.Render("GOANIME")
		return rows
	}, &theme), "spells the name")
	assert.NotEmpty(t, heroViolations(func(th *Theme, w int) []string {
		rows := nervHero(th, w)
		rows[0] = "x"
		return rows
	}, &theme), "no air")
	assert.NotEmpty(t, heroViolations(func(th *Theme, w int) []string {
		return append(make([]string, 0, nervHeroRows), strings.Split(strings.Repeat("\n", nervHeroRows-1), "\n")...)
	}, &theme), "no rings")
}
