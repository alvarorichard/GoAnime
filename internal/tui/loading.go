package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2/spinner"
)

// loadingMinimum keeps the loading screen up long enough to be read: a
// screen that flashes by looks like a fault.
const loadingMinimum = 700 * time.Millisecond

// RunLoading shows that something is loading while action runs: the loading
// screen in the colors of the theme in use, or a spinner with title in plain
// mode. Call it only with a terminal to draw on. It may return before action does (ctrl+c,
// a terminal error), so the caller waits for action itself.
func RunLoading(title string, action func()) error {
	return RunClean(func() error {
		if !Plain() {
			return runNERVLoading(title, action, func(m tea.Model) error {
				_, err := NewProgram(m).Run()
				return err
			})
		}
		kind := spinner.Line // the ASCII frames every console font carries
		if SpinnerDots() {
			kind = spinner.Dots
		}
		return spinner.New().WithTheme(SpinnerTheme()).
			Title(title).
			Type(kind).
			Action(action).
			Run()
	})
}

// runNERVLoading starts action and shows the loading screen until it ends.
func runNERVLoading(title string, action func(), run func(tea.Model) error) error {
	done := make(chan struct{})
	go func() {
		defer close(done)
		action()
	}()
	return run(newLoadingModel(title, done))
}

type loadingDoneMsg struct{}

type loadingModel struct {
	theme         Theme
	title         string
	done          <-chan struct{}
	motion        func() bool
	minimum       time.Duration
	now           func() time.Time
	started       time.Time
	finished      bool
	frame         int
	width, height int
}

func newLoadingModel(title string, done <-chan struct{}) *loadingModel {
	return &loadingModel{
		theme: CurrentTheme(), title: title, done: done, motion: animationsOn,
		minimum: loadingMinimum, now: time.Now, width: defaultShellWidth, height: defaultShellHeight,
	}
}

// Init starts the frame clock and waits for the work.
func (m *loadingModel) Init() tea.Cmd {
	m.started = m.now()
	done := m.done
	return tea.Batch(animTick(), func() tea.Msg {
		<-done
		return loadingDoneMsg{}
	})
}

// quitWhenReady leaves once the work is done and the screen has been up long
// enough.
func (m *loadingModel) quitWhenReady() tea.Cmd {
	if m.finished && m.now().Sub(m.started) >= m.minimum {
		return tea.Quit
	}
	return nil
}

// Update advances the clock; ctrl+c leaves at once.
func (m *loadingModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	case loadingDoneMsg:
		m.finished = true
		cmd := m.quitWhenReady()
		return m, cmd
	case animTickMsg:
		if m.motion() {
			m.frame++
		}
		if cmd := m.quitWhenReady(); cmd != nil {
			return m, cmd
		}
		return m, animTick()
	}
	return m, nil
}

// View fills the terminal with the loading screen.
func (m *loadingModel) View() tea.View {
	frame := 0
	if m.motion() {
		// Frame zero is the complete static illustration. Start the live
		// sequence at the first phase, even before the first tick.
		frame = m.frame + 1
	}
	view := tea.NewView(strings.Join(loadingScreen(&m.theme, m.title, frame, max(m.width, 1), max(m.height, 1)), "\n"))
	view.AltScreen = true
	view.WindowTitle = "GoAnime"
	return view
}

// RunNERVWait covers slow, non-interactive work between pickers. Fast lookups
// never switch buffers. Unlike a launch sequence this wait has no minimum
// duration and always joins the work, even if the renderer exits early.
func RunNERVWait(title string, work func()) {
	if !nervInteractive() || !animationsOn() {
		work()
		return
	}
	waitWithDisplay(work, 2*animInterval, func(done <-chan struct{}) {
		m := newLoadingModel(title, done)
		m.minimum = 0
		_, _ = NewProgram(m, tea.WithInput(nil)).Run()
	})
}

func waitWithDisplay(work func(), delay time.Duration, display func(<-chan struct{})) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		work()
	}()
	select {
	case <-done:
	case <-time.After(delay):
		display(done)
		<-done
	}
}
