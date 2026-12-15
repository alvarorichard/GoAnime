package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSeriesBriefingFitsAndSanitizes(t *testing.T) {
	theme := nervTheme(t)
	for _, w := range []int{1, 20, 39, 40, 75, 76, 99, 112} {
		got := seriesBriefing(&theme, "Show\n"+strings.Repeat("長", 80), "\x1b[2Jsource", "SUB", 500, false, w)
		assert.LessOrEqual(t, widest(got), w)
		assert.NotContains(t, got, "\x1b[2J")
		if w >= 20 {
			assert.Contains(t, ansi.Strip(got), "500 EPISODES")
		}
		if w >= 76 {
			assert.Contains(t, ansi.Strip(got), "SYNC GRAPH")
			assert.Contains(t, ansi.Strip(got), "MAGI SYSTEM")
			assert.Len(t, strings.Split(got, "\n"), 6)
		}
	}
	t.Setenv("GOANIME_LANG", "pt-BR")
	got := ansi.Strip(seriesBriefing(&theme, "Teste", "Fonte", "DUB", 1, true, 99))
	for _, label := range []string{"ARQUIVO DA MISSÃO", "Teste", "1 EPISÓDIO", "SÉRIE DE TV", "Fonte", "DUB"} {
		assert.Contains(t, got, label)
	}
}

func TestSortieSelectionTracksOriginalEpisode(t *testing.T) {
	nervTheme(t)
	items := episodeItems(500)
	for i := range items {
		items[i].Episode = i + 1
	}
	items[24].Episode = 37
	items[24].Label = "Special"
	opts := PickOptions{Breadcrumb: "Search > Episodes", Episodes: &EpisodeList{Title: "Show", Watched: 23}}
	m := newPickerModel(items, opts)
	view := ansi.Strip(sized(m, 99, 24))
	assert.Contains(t, view, "EPISODE 01")
	assert.Contains(t, view, "23/500 WATCHED")
	assert.Contains(t, view, "SYNC GRAPH")
	regPress(m, "down")
	assert.Contains(t, ansi.Strip(m.View().Content), "EPISODE 02")
	m.entries.SetFilterText("Special")
	for _, size := range [][2]int{{99, 24}, {80, 24}, {48, 16}, {24, 10}, {150, 42}} {
		w, h := size[0], size[1]
		view = ansi.Strip(sized(m, w, h))
		assert.LessOrEqual(t, widest(view), w)
		assert.LessOrEqual(t, len(strings.Split(view, "\n")), h)
		if w >= 48 {
			assert.Contains(t, view, episodeCard(37))
		}
	}
	assert.Contains(t, view, "23/500 WATCHED")
	m.entries.SetFilterText("missing")
	assert.NotContains(t, ansi.Strip(m.View().Content), episodeCard(37))
	assert.Contains(t, ansi.Strip(m.View().Content), "No matching episode")
	m.entries.SetFilterText("Special")
	require.True(t, regPress(m, "enter"))
	assert.Equal(t, 24, m.selectedIndex)
}

func TestNERVWaitAndFirstLoadingFrame(t *testing.T) {
	nervTheme(t)
	m := newLoadingModel("test", make(chan struct{}))
	m.motion = func() bool { return true }
	assert.NotContains(t, ansi.Strip(m.View().Content), loadingPhases[3].en)
	m.motion = func() bool { return false }
	assert.Contains(t, ansi.Strip(m.View().Content), loadingPhases[3].en)
	work := 0
	waitWithDisplay(func() { work++ }, time.Hour, func(<-chan struct{}) { t.Fatal("fast work opened a screen") })
	release := make(chan struct{})
	waitWithDisplay(func() { <-release; work++ }, 0, func(<-chan struct{}) { close(release) })
	assert.Equal(t, 2, work)
}

func TestScopeFramesKeepTheirGeometry(t *testing.T) {
	theme := nervTheme(t)
	for _, h := range []int{1, 2, 3, 7} {
		for frame := range 32 {
			lines := nervScope(&theme, 37, h, frame)
			require.Len(t, lines, h)
			for _, line := range lines {
				assert.Equal(t, 37, ansi.StringWidth(line))
			}
		}
	}
	assert.NotEqual(t, nervScope(&theme, 37, 6, 1), nervScope(&theme, 37, 6, 5))
}

func TestSortieBoardPreservesResumeAndThemeOptions(t *testing.T) {
	regPin(t, false)
	nervTheme(t)
	items := []PickItem{{Label: "Episode 19", Episode: 19}}
	opts := PickOptions{
		Episodes:     &EpisodeList{Title: "Show"},
		Panel:        &PickPanel{Label: "Continue", Title: "Episode 19", Progress: func() (float64, float64, bool) { return 720, 1440, true }},
		ActionsLabel: "Download", Actions: []PickAction{{Key: "d", Label: "this episode", Section: true}},
	}
	SetJapanese(false)
	for _, name := range evangelionThemes {
		require.NoError(t, SetActiveTheme(name))
		m := newPickerModel(items, opts)
		view := ansi.Strip(sized(m, 99, 30))
		assert.Contains(t, view, "TIME REMAINING")
		assert.Contains(t, view, "50.0%")
		assert.Contains(t, view, "this episode")
		assert.Contains(t, view, nervStation())
		assert.Empty(t, japaneseIn(view))
		assert.True(t, regPress(m, "d"))
		assert.Equal(t, "d", m.actionKey)
	}
	SetPlain(true)
	assert.NotContains(t, ansi.Strip(sized(newPickerModel(items, opts), 99, 30)), "NERV")
}

func TestNERVAnimationMilestones(t *testing.T) {
	regPin(t, false)
	theme := nervTheme(t)
	assert.Equal(t, 125*time.Millisecond, animInterval)
	assert.NotContains(t, strings.Join(bootText(&theme, 10), ""), "TOKYO-3")
	assert.Contains(t, ansi.Strip(strings.Join(bootScreen(&theme, 11, 110, 24), "\n")), "GOANIME  // TOKYO-3")
	assert.Contains(t, ansi.Strip(nervFooterRule(&theme, 90)), "TOKYO-3")
	_, left := commandColumns(91)
	_, right := commandColumns(92)
	assert.Zero(t, left)
	assert.Equal(t, 42, right)
	// At 32 rows the ease-out reveals 14, 24 and 30 lines.
	for i, want := range []int{14, 24, 30} {
		lines := nervWipe(&theme, strings.Repeat("marker\n", 32), i+1, 50, 32)
		assert.Equal(t, want, strings.Count(lines, "marker"))
	}
	transfer := &Transfer{Label: "Download", Percent: .5, State: TransferRunning}
	progress := ansi.Strip(renderNERVTransfer(&theme, transfer, 80, 3))
	assert.Contains(t, progress, "│  ")
	transfer.State = TransferDone
	assert.NotContains(t, ansi.Strip(renderNERVTransfer(&theme, transfer, 80, 3)), "│  ")
	assert.Contains(t, ansi.Strip(strings.Join(loadingScreen(&theme, "Opening", 1, 90, 24), "\n")), "NERV  /  TOKYO-3")
	// A wide waveform must move with the frame and retain a silent grid.
	still := ansi.Strip(strings.Join(nervScope(&theme, 65, 7, 0), "\n"))
	live := ansi.Strip(strings.Join(nervScope(&theme, 65, 7, 1), "\n"))
	assert.NotContains(t, still, "│")
	assert.Contains(t, live, "│")
}

func TestNERVLibraryIdentity(t *testing.T) {
	m := testLibrary(t)
	m.shell.Theme = nervTheme(t)
	m.shell.Resize(110, 24)
	view := ansi.Strip(m.View().Content)
	assert.Contains(t, view, "MEDIA ARCHIVE")
	assert.Contains(t, view, "ダウンロード")
	assert.Contains(t, view, "DETAILS")
}
