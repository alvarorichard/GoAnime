package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestClassicAnimationClock(t *testing.T) {
	classicTheme(t)
	assert.Empty(t, animClockViolations(realClock))
}

func TestClassicBootSequencePlaysOnceAndAnyKeyEndsIt(t *testing.T) {
	theme := classicTheme(t)
	require.True(t, theme.NERV)
	atFrame(t, 0)
	bootPlayed.Store(false)
	t.Cleanup(func() { bootPlayed.Store(false) })
	moving := func() bool { return true }

	home := newSearchHomeModel(SearchHomeOptions{})
	m := newAnimated(home, moving)
	require.NotNil(t, m.Init())
	_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	for range 14 {
		_, _ = m.Update(animTickMsg{})
	}
	shown := ansi.Strip(m.View().Content)
	assert.Contains(t, shown, magiLabel)
	assert.Contains(t, shown, magiNames[2])
	assert.NotContains(t, shown, "MAGI SEARCH", "drawn over the screen")

	_, _ = m.Update(keyMsg("n"))
	assert.Contains(t, ansi.Strip(m.View().Content), "MAGI SEARCH", "a key ends it")
	assert.Equal(t, "n", home.input.Value(), "and still types")

	again := newAnimated(newSearchHomeModel(SearchHomeOptions{}), moving)
	again.Init()
	assert.Zero(t, again.boot, "once per run")
}

func TestClassicNERVEffectsMoveOnlyInColor(t *testing.T) {
	theme := classicTheme(t)
	effects := map[string]func(int) string{
		"stripes right": func(f int) string { return hazardRun(&theme.Primary, &theme.Border, 12, f, 1) },
		"stripes left":  func(f int) string { return hazardRun(&theme.Primary, &theme.Border, 12, f, -1) },
		"bar glint":     func(f int) string { return nervBar(&theme, 20, 0.5, f) },
		"scan":          func(f int) string { return nervScan(&theme, "░", 20, 1, f) },
		"header": func(f int) string {
			atFrame(t, f)
			return nervHeaderRule(&theme, 80)
		},
		"magi pulse": func(f int) string {
			atFrame(t, f)
			return classicMagiVote(&theme, magiNames[0], false, 30)
		},
	}
	for name, draw := range effects {
		assert.Empty(t, motionViolations(draw, 40), name)
	}
}

func TestClassicCountdownBlinksAndRaisesTheEmergency(t *testing.T) {
	theme := classicTheme(t)
	draw := func(frame int, pos float64) string {
		atFrame(t, frame)
		return ansi.Strip(nervPanel(&theme, &panelContent{label: "x", progress: &panelProgress{position: pos, duration: 1000}}, 50, 40))
	}
	assert.NotEqual(t, draw(0, 500), draw(4, 500), "the colon blinks")
	assert.Equal(t, draw(0, 500), draw(8, 500))
	assert.NotContains(t, draw(0, 899), emergencyGloss)
	assert.Contains(t, draw(0, 900), emergencyGloss)
}
