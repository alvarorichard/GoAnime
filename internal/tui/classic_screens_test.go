package tui

import (
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestClassicEveryNamedScreenHasItsOwnConsoleTitle(t *testing.T) {
	classicTheme(t)
	seen := map[string]string{}
	for step := range stepGlosses {
		if step == "search" || step == "offline" {
			continue
		}
		label := classicNervScreenLabel("Search > " + step)
		assert.NotEqual(t, magiLabel, label, step)
		seen[step] = label
	}
	assert.Equal(t, magiLabel, classicNervScreenLabel("Search"))
	assert.Equal(t, magiLabel, classicNervScreenLabel(""))
	assert.Equal(t, magiLabel, classicNervScreenLabel("Search > Bocchi the Rock"), "a show's title")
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
	theme := classicTheme(t)
	assert.Empty(t, monitorViolations(nervMonitor, &theme))
}

func TestNERVMonitorMeta(t *testing.T) {
	theme := classicTheme(t)
	assert.NotEmpty(t, monitorViolations(func(_ *Theme, b string, _, _ int) string { return b }, &theme))
	assert.NotEmpty(t, monitorViolations(func(th *Theme, b string, w, h int) string { return nervMonitor(th, b, w, h-1) }, &theme))
	assert.NotEmpty(t, monitorViolations(func(th *Theme, _ string, w, h int) string { return nervMonitor(th, "", w, h) }, &theme))
}

func TestMonitorFrameOnlyOnWideNERVTerminals(t *testing.T) {
	theme := classicTheme(t)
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
func classicLoadingViolations(draw func(*Theme, string, int, int, int) []string, theme *Theme) []string {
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

// wipeViolations is the contract of the transition.
func classicWipeViolations(wipe func(*Theme, string, int, int, int) string, theme *Theme) []string {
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

func TestClassicTheNERVTransferScreen(t *testing.T) {
	classicTheme(t)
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
	theme := classicTheme(t)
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
