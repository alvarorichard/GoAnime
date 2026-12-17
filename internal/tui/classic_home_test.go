package tui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func TestClassicCommandCenterTiers(t *testing.T) {
	full := ansi.Strip(classicCommandModel(t, 130, 44, 2).View().Content)
	for _, want := range []string{"SPECIAL AGENCY NERV", nervMotto, "CONTINUE", "SORTIE LOG", "FAVORITES", "RECENT", "BALTHASAR-2", "CASPER-3", "MELCHIOR-1", "SORTIES 2", "HISTORY 1", "MAGI SEARCH", "SEELE", "SYNC GRAPH"} {
		assert.Contains(t, full, want)
	}
	assert.Contains(t, ansi.Strip(classicCommandModel(t, 130, 44, 0).View().Content), "STANDBY", "nothing to count down")
	single := ansi.Strip(classicCommandModel(t, 80, 24, 2).View().Content)
	assert.Contains(t, single, "SORTIE LOG")
	assert.NotContains(t, single, "BALTHASAR", "no second column")
	assert.NotContains(t, single, nervMotto, "no room for the title card")
	small := ansi.Strip(classicCommandModel(t, 50, 16, 2).View().Content)
	assert.NotContains(t, small, "SORTIE LOG")
	assert.Contains(t, small, "CONTINUE")
}

func TestClockPanelAndTriadFit(t *testing.T) {
	theme := classicTheme(t)
	now := time.Date(2026, 1, 1, 21, 7, 0, 0, time.UTC)
	clock := ansi.Strip(strings.Join(classicNervClockPanel(&theme, now, nervBoardWidth, 0), "\n"))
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

func TestSeelePlates(t *testing.T) {
	theme := classicTheme(t)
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

// classicCommandModel is commandModel under the original NERV layout.
func classicCommandModel(t *testing.T, w, h, rows int) *searchHomeModel {
	t.Helper()
	classicTheme(t)
	var cont []HomeContinueEntry
	for i := range rows {
		cont = append(cont, HomeContinueEntry{Key: fmt.Sprint(i), AnimeTitle: fmt.Sprintf("Show %02d", i), EpisodeNum: 19, Position: 724, Duration: 1440})
	}
	m := newSearchHomeModel(SearchHomeOptions{Continue: cont, Recent: []HomeRecentSearch{{Query: "bocchi"}}})
	_, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}
