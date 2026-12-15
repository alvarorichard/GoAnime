package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEveryNamedScreenHasItsOwnConsoleTitle(t *testing.T) {
	nervTheme(t)
	seen := map[string]string{}
	for step := range stepGlosses {
		if step == "search" || step == "offline" {
			continue
		}
		label := nervScreenLabel("Search > " + step)
		assert.NotEqual(t, magiLabel, label, step)
		seen[step] = label
	}
	assert.Equal(t, magiLabel, nervScreenLabel("Search"))
	assert.Equal(t, magiLabel, nervScreenLabel(""))
	assert.Equal(t, magiLabel, nervScreenLabel("Search > Bocchi the Rock"), "a show's title")
	assert.Contains(t, seen["next"], "NEXT EPISODE PREVIEW")
	assert.Contains(t, seen["next"], serviceGloss)
}

// monitorViolations is the contract of the monitor frame.
func monitorViolations(draw func(*Theme, string, int, int) string, theme *Theme) []string {
	var out []string
	for _, size := range [][2]int{{68, 3}, {96, 20}} {
		w, h := size[0], size[1]
		body := "one\n" + strings.Repeat("x", w+20)
		lines := strings.Split(ansi.Strip(draw(theme, body, w, h)), "\n")
		if len(lines) != h {
			out = append(out, "wrong height")
			continue
		}
		for _, l := range lines {
			if ansi.StringWidth(l) != w+hudInset {
				out = append(out, "wrong width")
			}
		}
		if !strings.HasPrefix(lines[0], "┌") || !strings.HasSuffix(lines[h-1], "┘") {
			out = append(out, "no corners")
		}
		if !strings.Contains(lines[0], "one") {
			out = append(out, "body lost")
		}
	}
	return out
}

func TestNERVMonitor(t *testing.T) {
	theme := nervTheme(t)
	assert.Empty(t, monitorViolations(nervMonitor, &theme))
}

func TestNERVMonitorMeta(t *testing.T) {
	theme := nervTheme(t)
	assert.NotEmpty(t, monitorViolations(func(_ *Theme, b string, _, _ int) string { return b }, &theme))
	assert.NotEmpty(t, monitorViolations(func(th *Theme, b string, w, h int) string { return nervMonitor(th, b, w, h-1) }, &theme))
	assert.NotEmpty(t, monitorViolations(func(th *Theme, _ string, w, h int) string { return nervMonitor(th, "", w, h) }, &theme))
}

func TestMonitorFrameOnlyOnWideNERVTerminals(t *testing.T) {
	theme := nervTheme(t)
	for _, c := range []struct{ width, want int }{{hudMinWidth - 1, hudMinWidth - 1}, {hudMinWidth, hudMinWidth - hudInset}, {120, 116}} {
		s := NewShell(&theme, "Search")
		s.Resize(c.width, 30)
		got, _ := s.ContentSize()
		assert.Equal(t, c.want, got, c.width)
		view := ansi.Strip(s.Render("body", nil))
		assert.Equal(t, c.width >= hudMinWidth, strings.Contains(view, "┌"), c.width)
		assert.LessOrEqual(t, widest(view), c.width)
	}
	plain := NewTheme(true)
	s := NewShell(&plain, "Search")
	s.Resize(120, 30)
	got, _ := s.ContentSize()
	assert.Equal(t, 120, got)
}

// loadingViolations is the contract of the loading screen: it fills the
// terminal and names the work.
func loadingViolations(draw func(*Theme, string, int, int, int) []string, theme *Theme) []string {
	var out []string
	for _, size := range [][2]int{{10, 3}, {bootMinWidth, bootMinHeight}, {80, 24}, {200, 60}} {
		for _, f := range []int{0, 1, 9, 40} {
			rows := draw(theme, "Loading stream...", f, size[0], size[1])
			if len(rows) != size[1] {
				out = append(out, "wrong height")
			}
			text := ansi.Strip(strings.Join(rows, "\n"))
			if widest(text) > size[0] {
				out = append(out, "too wide")
			}
			if !strings.Contains(text, "Load") {
				out = append(out, "no title")
			}
		}
	}
	first := ansi.Strip(strings.Join(draw(theme, "x", 1, 80, 30), "\n"))
	last := ansi.Strip(strings.Join(draw(theme, "x", 40, 80, 30), "\n"))
	if strings.Contains(first, loadingPhases[3].en) || !strings.Contains(last, loadingPhases[3].en) {
		out = append(out, "the launch does not proceed in steps")
	}
	a, b := strings.Join(draw(theme, "x", 20, 80, 30), "\n"), strings.Join(draw(theme, "x", 22, 80, 30), "\n")
	if ansi.Strip(a) == ansi.Strip(b) {
		out = append(out, "the waveform is still")
	}
	return out
}

func TestLoadingScreen(t *testing.T) {
	theme := nervTheme(t)
	assert.Empty(t, loadingViolations(loadingScreen, &theme))
}

func TestLoadingScreenMeta(t *testing.T) {
	theme := nervTheme(t)
	mutants := map[string]func(*Theme, string, int, int, int) []string{
		"short":    func(th *Theme, s string, f, w, h int) []string { return loadingScreen(th, s, f, w, h)[1:] },
		"wide":     func(th *Theme, s string, f, w, h int) []string { return loadingScreen(th, s, f, w+9, h) },
		"nameless": func(th *Theme, _ string, f, w, h int) []string { return loadingScreen(th, "", f, w, h) },
		"frozen":   func(th *Theme, s string, _, w, h int) []string { return loadingScreen(th, s, 40, w, h) },
	}
	for name, fn := range mutants {
		assert.NotEmpty(t, loadingViolations(fn, &theme), "mutant not caught: "+name)
	}
}

func TestLoadingModelWaitsForTheWorkAndTheMinimum(t *testing.T) {
	nervTheme(t)
	clock := time.Unix(100, 0)
	done := make(chan struct{})
	m := newLoadingModel("Loading stream...", done)
	m.now = func() time.Time { return clock }
	m.motion = func() bool { return true }
	require.NotNil(t, m.Init())

	_, cmd := m.Update(animTickMsg{})
	assert.NotNil(t, cmd)
	assert.Equal(t, 1, m.frame)
	_, cmd = m.Update(loadingDoneMsg{})
	assert.Nil(t, cmd, "done, but it flashed by")
	clock = clock.Add(loadingMinimum)
	_, cmd = m.Update(animTickMsg{})
	require.NotNil(t, cmd)
	assert.Equal(t, tea.Quit(), cmd())

	_, _ = m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	view := m.View()
	assert.True(t, view.AltScreen)
	assert.Contains(t, ansi.Strip(view.Content), "Loading stream...")
}

func TestLoadingModelStandsStillAndLeavesOnCtrlC(t *testing.T) {
	nervTheme(t)
	m := newLoadingModel("x", make(chan struct{}))
	m.motion = func() bool { return false }
	m.Init()
	_, cmd := m.Update(animTickMsg{})
	assert.NotNil(t, cmd, "still ticking, to notice the minimum")
	assert.Zero(t, m.frame)
	_, cmd = m.Update(keyMsg("a"))
	assert.Nil(t, cmd)
	_, cmd = m.Update(keyMsg("ctrl+c"))
	require.NotNil(t, cmd)
	assert.Equal(t, tea.Quit(), cmd())
}

func TestRunNERVLoadingRunsTheActionOnce(t *testing.T) {
	nervTheme(t)
	ran := make(chan struct{}, 2)
	err := runNERVLoading("x", func() { ran <- struct{}{} }, func(m tea.Model) error {
		<-m.(*loadingModel).done
		return nil
	})
	require.NoError(t, err)
	assert.Len(t, ran, 1)
}

// wipeViolations is the contract of the transition.
func wipeViolations(wipe func(*Theme, string, int, int, int) string, theme *Theme) []string {
	var out []string
	content := strings.TrimSuffix(strings.Repeat("row\n", 24), "\n")
	shown := 0
	for step := 1; step <= wipeFrames; step++ {
		got := ansi.Strip(wipe(theme, content, step, 40, 24))
		if len(strings.Split(got, "\n")) != 24 || widest(got) > 40 {
			out = append(out, "wrong size")
		}
		edges := 0
		for line := range strings.SplitSeq(got, "\n") {
			if strings.Contains(line, "╱") {
				edges++
			}
		}
		if edges != 2 {
			out = append(out, "no stripes at both edges")
		}
		n := strings.Count(got, "row")
		if n < shown || n >= 24 {
			out = append(out, "does not open step by step")
		}
		shown = n
	}
	if wipe(theme, content, 0, 40, 24) != content || wipe(theme, "row", wipeFrames+1, 40, 24) != "row" {
		out = append(out, "an open screen is changed")
	}
	return out
}

func TestNERVWipe(t *testing.T) {
	theme := nervTheme(t)
	assert.Empty(t, wipeViolations(nervWipe, &theme))
}

func TestNERVWipeMeta(t *testing.T) {
	theme := nervTheme(t)
	assert.NotEmpty(t, wipeViolations(func(_ *Theme, c string, _, _, _ int) string { return c }, &theme))
	assert.NotEmpty(t, wipeViolations(func(th *Theme, c string, _, w, h int) string { return nervWipe(th, c, 1, w, h) }, &theme))
}

func TestANewScreenOpensAndAKeyEndsTheOpening(t *testing.T) {
	nervTheme(t)
	m := newAnimated(&fakeScreen{}, func() bool { return true })
	m.Init()
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.NotEqual(t, "screen", m.View().Content)
	for range wipeFrames {
		_, _ = m.Update(animTickMsg{})
	}
	assert.Equal(t, "screen", m.View().Content)

	m = newAnimated(&fakeScreen{}, func() bool { return true })
	m.Init()
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, _ = m.Update(keyMsg("enter"))
	assert.Equal(t, "screen", m.View().Content)
	assert.Len(t, m.inner.(*fakeScreen).got, 2, "the key still acts: only the boot sequence holds it")
}

func TestTheNERVTransferScreen(t *testing.T) {
	nervTheme(t)
	transfer := Transfer{Label: "Download", Gloss: "ダウンロード", Title: "Namakura Gatana", Bar: "=====", Percent: 0.42, Stats: "1 MB"}
	for _, width := range []int{20, 40, 80, 200} {
		assert.LessOrEqual(t, widest(RenderTransfer(&transfer, width)), width)
	}
	running := ansi.Strip(RenderTransfer(&transfer, 80))
	assert.Contains(t, running, "DATA TRANSFER")
	assert.Contains(t, running, "42%")
	assert.Contains(t, running, strings.TrimRight(bigClock("42")[0], " "))
	assert.Contains(t, running, "ctrl+c")
	assert.True(t, strings.HasSuffix(running, "\n"), "what prints next must not overwrite it")

	transfer.State, transfer.Percent = TransferDone, 1
	done := ansi.Strip(RenderTransfer(&transfer, 80))
	assert.Contains(t, done, "MISSION COMPLETE")
	assert.Contains(t, done, congratulationsGloss)
	transfer.State, transfer.Status = TransferFailed, "disk full"
	failed := ansi.Strip(RenderTransfer(&transfer, 80))
	assert.Contains(t, failed, "EMERGENCY")
	assert.Contains(t, failed, "disk full")
}

func TestNERVWaveMovesAndKeepsItsSize(t *testing.T) {
	theme := nervTheme(t)
	for _, rows := range []int{1, 3} {
		for f := range 30 {
			got := nervWave(&theme.Meter, 33, rows, f)
			require.Len(t, got, rows)
			for _, l := range got {
				assert.Equal(t, 33, ansi.StringWidth(l))
			}
		}
	}
	assert.NotEqual(t, nervWave(&theme.Meter, 33, 3, 1), nervWave(&theme.Meter, 33, 3, 4))
}
