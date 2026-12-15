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
	for _, want := range []string{"SPECIAL AGENCY NERV", nervMotto, "CONTINUE", "SORTIE LOG", "FAVORITES", "RECENT", "BALTHASAR-2", "CASPER-3", "MELCHIOR-1", "SORTIES 2", "HISTORY 1", "MAGI SEARCH", "SEELE", "SYNC GRAPH"} {
		assert.Contains(t, full, want)
	}
	assert.Contains(t, ansi.Strip(commandModel(t, 130, 44, 0).View().Content), "STANDBY", "nothing to count down")
	single := ansi.Strip(commandModel(t, 80, 24, 2).View().Content)
	assert.Contains(t, single, "SORTIE LOG")
	assert.NotContains(t, single, "BALTHASAR", "no second column")
	assert.NotContains(t, single, nervMotto, "no room for the title card")
	small := ansi.Strip(commandModel(t, 50, 16, 2).View().Content)
	assert.NotContains(t, small, "SORTIE LOG")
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

func TestClockPanelAndTriadFit(t *testing.T) {
	theme := nervTheme(t)
	now := time.Date(2026, 1, 1, 21, 7, 0, 0, time.UTC)
	clock := ansi.Strip(strings.Join(nervClockPanel(&theme, now, nervBoardWidth, 0), "\n"))
	assert.Contains(t, clock, strings.TrimRight(bigClock("21:07")[0], " "))
	assert.Equal(t, nervBoardWidth, widest(clock))
	for f := range 30 {
		triad := ansi.Strip(strings.Join(magiTriad(&theme, [3]magiStat{{"HISTORY", 5}, {"ARCHIVE", 3}, {"SORTIES", 2}}, nervBoardWidth, f), "\n"))
		assert.Equal(t, nervBoardWidth, widest(triad))
		for _, want := range append(magiNames[:], "HISTORY 5", "ARCHIVE 3", "SORTIES 2") {
			assert.Contains(t, triad, want)
		}
	}
}

// cardViolations is the contract of the title-card numbering.
func cardViolations(card func(int) string) []string {
	var out []string
	for n, want := range map[int]string{
		1: "第壱話", 2: "第弐話", 4: "第四話", 7: "第七話", 10: "第拾話", 11: "第拾壱話", 19: "第拾九話",
		20: "第弐拾話", 26: "第弐拾六話", 100: "第百話", 115: "第百拾伍話", 999: "第九百九拾九話",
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

func TestSeelePlates(t *testing.T) {
	theme := nervTheme(t)
	for _, width := range []int{0, 8, 9, 30, 42, 200} {
		for f := range 60 {
			rows := seelePlates(&theme, width, f)
			if width < 9 {
				assert.Empty(t, rows)
				continue
			}
			require.Len(t, rows, 5)
			assert.LessOrEqual(t, widest(strings.Join(rows, "\n")), width)
		}
	}
	all := ansi.Strip(strings.Join(seelePlates(&theme, 200, 0), "\n"))
	assert.Equal(t, 5, strings.Count(all, "SOUND"))
	assert.Contains(t, all, "05")
}
