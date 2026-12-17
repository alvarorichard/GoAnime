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

// atFrame draws with the clock at n and puts it back.
func atFrame(t *testing.T, n int) {
	t.Helper()
	prev := animFrame.Load()
	animFrame.Store(int64(n))
	t.Cleanup(func() { animFrame.Store(prev) })
}

// fakeScreen is a screen that only records what reaches it.
type fakeScreen struct {
	got  []tea.Msg
	quit bool
}

func (f *fakeScreen) Init() tea.Cmd { return nil }
func (f *fakeScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	f.got = append(f.got, msg)
	if f.quit {
		return f, tea.Quit
	}
	return f, nil
}
func (f *fakeScreen) View() tea.View { return tea.NewView("screen") }

// clock is the part of the wrapper a contract drives.
type clock interface{ tea.Model }

// clockViolationsFor is the contract of the frame clock.
func animClockViolations(build func(tea.Model, func() bool) clock) []string {
	var out []string
	animFrame.Store(0)
	defer animFrame.Store(0)
	moving := false
	screen := &fakeScreen{}
	m := build(screen, func() bool { return moving })

	if m.Init() != nil {
		out = append(out, "a still theme starts no clock")
	}
	if _, cmd := m.Update(keyMsg("a")); cmd != nil {
		out = append(out, "a still theme schedules frames")
	}
	moving = true // the theme changed under the screen
	if _, cmd := m.Update(keyMsg("b")); cmd == nil {
		out = append(out, "the clock does not start")
	}
	if _, cmd := m.Update(keyMsg("c")); cmd != nil {
		out = append(out, "a second clock starts")
	}
	before := len(screen.got)
	if _, cmd := m.Update(animTickMsg{}); cmd == nil || frameNo() != 1 {
		out = append(out, "the clock does not advance")
	}
	if len(screen.got) != before {
		out = append(out, "the screen sees the clock")
	}
	moving = false
	if _, cmd := m.Update(animTickMsg{}); cmd != nil || frameNo() != 0 {
		out = append(out, "the clock does not stop and reset")
	}
	screen.quit = true
	if _, cmd := m.Update(keyMsg("q")); cmd == nil {
		out = append(out, "the screen's command is lost")
	}
	if len(screen.got) != 4 {
		out = append(out, "messages do not reach the screen")
	}
	if m.View().Content != "screen" {
		out = append(out, "the screen is not drawn")
	}
	return out
}

func realClock(inner tea.Model, motion func() bool) clock { return newAnimated(inner, motion) }

func TestAnimationClock(t *testing.T) {
	nervTheme(t)
	assert.Empty(t, animClockViolations(realClock))
}

type brokenClock struct {
	*animated
	fault string
}

func (b brokenClock) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch b.fault {
	case "restarts":
		b.ticking = false
	case "forwards ticks":
		if _, ok := msg.(animTickMsg); ok {
			b.inner.Update(msg)
		}
	case "never stops":
		if _, ok := msg.(animTickMsg); ok {
			animFrame.Add(1)
			return b, animTick()
		}
	case "swallows keys":
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return b, nil
		}
	}
	return b.animated.Update(msg)
}

func TestAnimationClockMeta(t *testing.T) {
	for _, fault := range []string{"restarts", "forwards ticks", "never stops", "swallows keys"} {
		got := animClockViolations(func(inner tea.Model, motion func() bool) clock {
			return brokenClock{newAnimated(inner, motion), fault}
		})
		assert.NotEmpty(t, got, "mutant not caught: "+fault)
	}
}

func TestBootSequencePlaysOnceAndAnyKeyEndsIt(t *testing.T) {
	theme := nervTheme(t)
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
	assert.NotContains(t, shown, "SEARCH", "drawn over the screen")

	_, _ = m.Update(keyMsg("n"))
	assert.Contains(t, ansi.Strip(m.View().Content), "SEARCH", "a key ends it")
	assert.Equal(t, "n", home.input.Value(), "and still types")

	again := newAnimated(newSearchHomeModel(SearchHomeOptions{}), moving)
	again.Init()
	assert.Zero(t, again.boot, "once per run")
}

func TestBootSequenceEndsByItselfAndSkipsSmallScreens(t *testing.T) {
	nervTheme(t)
	atFrame(t, 0)
	m := newAnimated(&fakeScreen{}, func() bool { return true })
	m.boot = 1
	for _, size := range []tea.WindowSizeMsg{{Width: bootMinWidth - 1, Height: 30}, {Width: 80, Height: bootMinHeight - 1}} {
		_, _ = m.Update(size)
		assert.Equal(t, "screen", m.View().Content, "%v", size)
	}
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	assert.NotEqual(t, "screen", m.View().Content)
	for range bootFrames {
		_, _ = m.Update(animTickMsg{})
	}
	assert.Equal(t, "screen", m.View().Content)
}

func TestBootSequenceDoesNotPlayOverOtherScreens(t *testing.T) {
	bootPlayed.Store(false)
	t.Cleanup(func() { bootPlayed.Store(false) })
	m := newAnimated(&fakeScreen{}, func() bool { return true })
	m.Init()
	assert.Zero(t, m.boot)
	still := newAnimated(newSearchHomeModel(SearchHomeOptions{}), func() bool { return false })
	still.Init()
	assert.Zero(t, still.boot)
	assert.False(t, bootPlayed.Load())
}

func TestUnwrapAnimated(t *testing.T) {
	screen := &fakeScreen{}
	assert.Same(t, screen, unwrapAnimated(newAnimated(screen, nil)))
	assert.Same(t, screen, unwrapAnimated(screen))
	assert.Nil(t, unwrapAnimated(nil))
}

func TestAnimationsFollowTheThemeAndTheEnvironment(t *testing.T) {
	nervTheme(t)
	t.Setenv(NoAnimationEnv, "")
	assert.True(t, animationsOn())
	t.Setenv(NoAnimationEnv, "0")
	assert.True(t, animationsOn())
	t.Setenv(NoAnimationEnv, "1")
	assert.False(t, animationsOn())
	t.Setenv(NoAnimationEnv, "")
	require.NoError(t, SetActiveTheme("nord"))
	assert.True(t, animationsOn(), "every colored theme has its transitions")
	require.NoError(t, SetActiveTheme("evangelion"))
	SetPlain(true)
	t.Cleanup(func() { SetPlain(false) })
	assert.False(t, animationsOn(), "plain mode stays still")
}

// motionViolations is the contract of an effect: it moves, but only in color.
func motionViolations(draw func(frame int) string, frames int) []string {
	var out []string
	still, moved := draw(0), false
	for f := 1; f <= frames; f++ {
		got := draw(f)
		if ansi.Strip(got) != ansi.Strip(still) {
			out = append(out, "characters changed")
		}
		if got != still {
			moved = true
		}
	}
	if !moved {
		out = append(out, "nothing moves")
	}
	return out
}

func TestNERVEffectsMoveOnlyInColor(t *testing.T) {
	theme := nervTheme(t)
	effects := map[string]func(int) string{
		"stripes right": func(f int) string { return hazardRun(&theme.Primary, &theme.Border, 12, f, 1) },
		"stripes left":  func(f int) string { return hazardRun(&theme.Primary, &theme.Border, 12, f, -1) },
		"bar glint":     func(f int) string { return nervBar(&theme, 20, 0.5, f) },
		"scan":          func(f int) string { return nervScan(&theme, "░", 20, 1, f) },
		"magi pulse": func(f int) string {
			atFrame(t, f)
			return magiVote(&theme, magiNames[0], false, 30)
		},
	}
	for name, draw := range effects {
		assert.Empty(t, motionViolations(draw, 40), name)
	}
}

func TestNERVEffectsMeta(t *testing.T) {
	theme := nervTheme(t)
	assert.NotEmpty(t, motionViolations(func(int) string { return theme.Primary.Render("///") }, 8), "still")
	assert.NotEmpty(t, motionViolations(func(f int) string { return strings.Repeat("/", 4+f%2) }, 8), "shifting")
	assert.Equal(t, 20, ansi.StringWidth(nervBar(&theme, 20, 1, 5)))
	for f := range 60 {
		for _, ratio := range []float64{0, 0.04, 0.5, 1} {
			assert.Equal(t, 20, ansi.StringWidth(nervBar(&theme, 20, ratio, f)), "%d %v", f, ratio)
		}
		assert.Equal(t, 9, ansi.StringWidth(nervScan(&theme, "░", 9, 3, f)), "%d", f)
	}
}

func TestStripesTravel(t *testing.T) {
	right := func(i, f int) bool { return hazardLit(i, f, 1) }
	left := func(i, f int) bool { return hazardLit(i, f, -1) }
	for f := range 8 {
		for i := range 8 {
			assert.Equal(t, right(i, f), right(i+1, f+1))
			assert.Equal(t, left(i+1, f), left(i, f+1))
		}
	}
	assert.True(t, right(0, 0))
	assert.False(t, right(2, 0))
}

func TestCountdownBlinksAndRaisesTheEmergency(t *testing.T) {
	theme := nervTheme(t)
	draw := func(frame int, pos float64) string {
		atFrame(t, frame)
		return ansi.Strip(nervPanel(&theme, &panelContent{label: "x", progress: &panelProgress{position: pos, duration: 1000}}, 50, 40))
	}
	assert.NotEqual(t, draw(0, 500), draw(4, 500), "the colon blinks")
	assert.Equal(t, draw(0, 500), draw(8, 500))
	assert.NotContains(t, draw(0, 899), "EMERGENCY")
	assert.Contains(t, draw(0, 900), "EMERGENCY")
}

// bootViolations is the contract of one frame of the boot sequence: it fills
// the screen exactly.
func bootViolations(draw func(*Theme, int, int, int) []string, theme *Theme) []string {
	var out []string
	for _, size := range [][2]int{{bootMinWidth, bootMinHeight}, {80, 24}, {200, 60}, {41, 15}} {
		for f := 1; f <= bootFrames; f++ {
			rows := draw(theme, f, size[0], size[1])
			if len(rows) != size[1] {
				out = append(out, "wrong height")
			}
			for _, r := range rows {
				if ansi.StringWidth(r) > size[0] {
					out = append(out, "too wide")
				}
			}
		}
	}
	early, late := ansi.Strip(strings.Join(draw(theme, 1, 80, 24), "\n")), ansi.Strip(strings.Join(draw(theme, bootFrames, 80, 24), "\n"))
	if strings.Contains(early, magiNames[0]) || !strings.Contains(late, magiNames[2]) {
		out = append(out, "the MAGI do not come on line in turn")
	}
	if !strings.Contains(late, "GOANIME") || !strings.ContainsRune(late, '│') {
		out = append(out, "no title or no field")
	}
	return out
}

func TestBootScreen(t *testing.T) {
	theme := nervTheme(t)
	assert.Empty(t, bootViolations(bootScreen, &theme))
}

func TestBootScreenMeta(t *testing.T) {
	theme := nervTheme(t)
	assert.NotEmpty(t, bootViolations(func(th *Theme, f, w, h int) []string { return bootScreen(th, f, w, h-1) }, &theme))
	assert.NotEmpty(t, bootViolations(func(th *Theme, f, w, h int) []string { return bootScreen(th, f, w+4, h) }, &theme))
	assert.NotEmpty(t, bootViolations(func(th *Theme, _, w, h int) []string { return bootScreen(th, bootFrames, w, h) }, &theme))
}

func TestSkippingTheBootSequenceNeverQuitsOrPicks(t *testing.T) {
	for _, key := range []string{"esc", "enter", " ", "down"} {
		screen := &fakeScreen{}
		m := newAnimated(screen, func() bool { return false })
		m.boot = 3
		_, _ = m.Update(keyMsg(key))
		assert.Zero(t, m.boot, "%q skips", key)
		assert.Empty(t, screen.got, "%q stays with the boot sequence", key)
		_, _ = m.Update(keyMsg(key))
		assert.Len(t, screen.got, 1, "%q works as usual afterwards", key)
	}
	for _, key := range []string{"a", "ctrl+c"} {
		screen := &fakeScreen{}
		m := newAnimated(screen, func() bool { return false })
		m.boot = 3
		_, _ = m.Update(keyMsg(key))
		assert.Len(t, screen.got, 1, "%q reaches the screen", key)
	}
}

// openingViolations is the contract of the other themes' motion: a screen
// opens with the wipe, the clock stops once it is open, and the sequence that
// belongs to Evangelion never plays.
func openingViolations(build func(tea.Model, func() bool) tea.Model) []string {
	var out []string
	animFrame.Store(0)
	defer animFrame.Store(0)
	bootPlayed.Store(false)
	m := build(newSearchHomeModel(SearchHomeOptions{}), func() bool { return true })
	if m.Init() == nil {
		out = append(out, "no clock for the opening")
	}
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if bootPlayed.Load() {
		out = append(out, "the boot sequence plays outside Evangelion")
	}
	opening := m.View().Content
	for range wipeFrames - 1 {
		if _, cmd := m.Update(animTickMsg{}); cmd == nil {
			out = append(out, "the clock stops before the screen is open")
		}
	}
	// The tick that opens the screen is the last one.
	if _, cmd := m.Update(animTickMsg{}); cmd != nil || frameNo() != 0 {
		out = append(out, "the clock keeps running on a screen that is open")
	}
	if m.View().Content == opening {
		out = append(out, "the screen did not open")
	}
	return out
}

func TestOtherThemesOpenWithAWipeAndThenStop(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	SetThemeIsDark(true)
	for _, name := range []string{"goanime", "nord", "dracula"} {
		require.NoError(t, SetActiveTheme(name))
		assert.Empty(t, openingViolations(func(in tea.Model, motion func() bool) tea.Model { return newAnimated(in, motion) }), name)
	}
}

func TestOpeningMeta(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	SetThemeIsDark(true)
	require.NoError(t, SetActiveTheme("nord"))
	still := func(in tea.Model, _ func() bool) tea.Model { return newAnimated(in, func() bool { return false }) }
	assert.NotEmpty(t, openingViolations(still), "a theme that never opens")
	always := func(in tea.Model, motion func() bool) tea.Model {
		a := newAnimated(in, motion)
		return foreverClock{a}
	}
	assert.NotEmpty(t, openingViolations(always), "a clock that never stops")
}

// foreverClock keeps ticking after the screen is open.
type foreverClock struct{ *animated }

func (f foreverClock) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(animTickMsg); ok {
		f.animated.Update(msg)
		return f, animTick()
	}
	return f.animated.Update(msg)
}
