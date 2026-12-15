package tui

import (
	"os"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
)

// The motion of the interface. It only ever changes colors and characters in
// cells the screen already draws, so it needs nothing from the terminal beyond
// what the still layout does: no blink attribute, no graphics, the same over
// SSH, in a Windows console or in a multiplexer. Every colored theme opens its
// screens with a wipe and has the loading screen; the Evangelion themes also
// keep the clock running for the countdown, the bar's glint and the boot
// sequence. Plain mode and GOANIME_NO_ANIMATION keep everything still.

// animInterval is one frame. About eight a second reads as motion and costs a
// slow link very little: only the cells that changed are sent.
const animInterval = time.Second / 8

// NoAnimationEnv turns the motion off when set to anything but "" or "0".
const NoAnimationEnv = "GOANIME_NO_ANIMATION"

var (
	// animFrame is the frame being drawn. Zero is the still picture, which is
	// what a screen draws when nothing is animating it.
	animFrame atomic.Int64
	// bootPlayed keeps the boot sequence to once per run.
	bootPlayed atomic.Bool
)

func frameNo() int { return int(animFrame.Load()) }

// animationsOn reports whether the interface moves: any colored theme does,
// unless GOANIME_NO_ANIMATION is set.
func animationsOn() bool {
	if v := os.Getenv(NoAnimationEnv); v != "" && v != "0" {
		return false
	}
	return !Plain()
}

// runsContinuously reports whether the theme in use keeps the clock running
// for its own motion. The others need it only while a screen opens.
func runsContinuously() bool { return CurrentTheme().NERV }

type animTickMsg struct{}

func animTick() tea.Cmd {
	return tea.Tick(animInterval, func(time.Time) tea.Msg { return animTickMsg{} })
}

// animated runs a screen with a frame clock, so that no screen needs its own.
// The clock runs only while the theme moves, and starts or stops when the
// theme changes under it, as it does while themes are previewed.
type animated struct {
	inner   tea.Model
	motion  func() bool
	ticking bool
	// boot is the boot sequence's frame, 0 when it is not showing.
	boot int
	// wipe is the frame of the screen's opening, 0 once it is open.
	wipe          int
	width, height int
}

func newAnimated(inner tea.Model, motion func() bool) *animated {
	return &animated{inner: inner, motion: motion}
}

// Init starts the screen and, when the theme moves, the clock. The first time
// the home screen opens in a run it also starts the boot sequence.
func (a *animated) Init() tea.Cmd {
	if _, home := a.inner.(*searchHomeModel); home && a.motion() && runsContinuously() && bootPlayed.CompareAndSwap(false, true) {
		a.boot = 1
	}
	if a.boot == 0 && a.motion() {
		a.wipe = 1
	}
	return tea.Batch(a.inner.Init(), a.start())
}

func (a *animated) start() tea.Cmd {
	if a.ticking || !a.motion() || (!runsContinuously() && a.wipe == 0) {
		return nil
	}
	a.ticking = true
	return animTick()
}

// Update advances the clock and hands everything else to the screen. A key
// ends the boot sequence. Typing and ctrl+c still reach the screen; esc,
// enter, space and the arrows only skip, so none quits or picks by accident.
func (a *animated) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case animTickMsg:
		if !a.motion() {
			a.ticking, a.boot, a.wipe = false, 0, 0
			animFrame.Store(0)
			return a, nil
		}
		animFrame.Add(1)
		if a.wipe > 0 {
			a.wipe = (a.wipe + 1) % (wipeFrames + 1)
		}
		if !runsContinuously() && a.wipe == 0 && a.boot == 0 {
			// The screen is open and this theme has nothing else to move.
			a.ticking = false
			animFrame.Store(0)
			return a, nil
		}
		if a.boot > 0 {
			a.boot++
			if a.boot > bootFrames {
				a.boot = 0
			}
		}
		return a, animTick()
	case tea.KeyPressMsg:
		a.wipe = 0
		if a.boot > 0 {
			a.boot = 0
			if msg.String() != "ctrl+c" && strings.TrimSpace(msg.Text) == "" {
				cmd := a.start()
				return a, cmd
			}
		}
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
	}
	next, cmd := a.inner.Update(msg)
	a.inner = next
	return a, tea.Batch(cmd, a.start())
}

// View is the screen's, with the boot sequence drawn over it while it runs.
func (a *animated) View() tea.View {
	view := a.inner.View()
	if a.boot > 0 && a.width >= bootMinWidth && a.height >= bootMinHeight {
		theme := CurrentTheme()
		view.Content = strings.Join(bootScreen(&theme, a.boot, a.width, a.height), "\n")
		view.Cursor = nil
	} else if a.wipe > 0 && a.height >= bootMinHeight {
		theme := CurrentTheme()
		view.Content = nervWipe(&theme, view.Content, a.wipe, a.width, a.height)
		view.Cursor = nil
	}
	return view
}

// unwrapAnimated gives back the screen a program ran.
func unwrapAnimated(model tea.Model) tea.Model {
	if a, ok := model.(*animated); ok {
		return a.inner
	}
	return model
}

// runAnimated runs a screen to its end and returns it as it finished.
func runAnimated(model tea.Model) (tea.Model, error) {
	final, err := NewProgram(newAnimated(model, animationsOn)).Run()
	return unwrapAnimated(final), err
}
