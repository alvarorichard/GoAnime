package tui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestSearchHomeWelcome(t *testing.T) {
	configDir := t.TempDir()
	newHome := func() *searchHomeModel {
		m := newSearchHomeModel(SearchHomeOptions{})
		m.claimWelcome = func() bool { return claimWelcome(configDir) }
		return m
	}
	size := tea.WindowSizeMsg{Width: 80, Height: 24}
	first := newHome()
	if _, cmd := first.Update(tea.WindowSizeMsg{Width: 30, Height: 12}); cmd != nil || first.welcomeFrame != 0 {
		t.Fatal("welcome started in a terminal too small for the dragon")
	}
	if _, cmd := first.Update(size); cmd == nil || first.welcomeFrame != 1 {
		t.Fatal("first eligible home did not start the welcome")
	}
	initial := ansi.Strip(first.View().Content)
	if !strings.Contains(initial, "esc · skip") {
		t.Fatal("welcome did not show its skip prompt")
	}
	first.Update(welcomeTickMsg{})
	if initial == ansi.Strip(first.View().Content) {
		t.Fatal("dragon did not move on the next frame")
	}
	for range welcomeFrames - 1 {
		first.Update(welcomeTickMsg{})
	}
	if first.welcomeFrame != 0 {
		t.Fatal("welcome did not end automatically")
	}
	next := newHome()
	if _, cmd := next.Update(size); cmd != nil || next.welcomeFrame != 0 {
		t.Fatal("welcome repeated on a subsequent launch")
	}
}

func TestSearchHomeWelcomeKeepsTyping(t *testing.T) {
	m := newSearchHomeModel(SearchHomeOptions{})
	m.welcomeFrame = 1
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.welcomeFrame != 0 || m.input.Value() != "a" {
		t.Fatal("typing during the welcome should open the home and keep the keystroke")
	}
	m.welcomeFrame = 1
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.welcomeFrame != 0 || m.input.Value() != "a" {
		t.Fatal("esc should skip the welcome and preserve the query")
	}
}

func TestDragonHoldsItsGroundThroughTheExhale(t *testing.T) {
	m := newSearchHomeModel(SearchHomeOptions{})
	// The crown is fully revealed before the jaw opens. Its contours must
	// stay in the same screen cells even as firelight changes their colors.
	crown := func(frame int) string {
		m.welcomeFrame = frame
		lines := strings.Split(ansi.Strip(m.welcomeView(80, 24)), "\n")
		var contour strings.Builder
		for _, line := range lines[:9] {
			contour.WriteString(string([]rune(line)[40:]))
		}
		return contour.String()
	}
	before := crown(16)
	if !strings.ContainsAny(before, "▀▄") {
		t.Fatal("expected a visible crown before the attack")
	}
	for frame := 17; frame <= 49; frame++ {
		if crown(frame) != before {
			t.Fatalf("dragon shifted during the exhale at frame %d", frame)
		}
	}
}

func TestWelcomeTitleStaysReadable(t *testing.T) {
	m := newSearchHomeModel(SearchHomeOptions{})
	for _, size := range [][2]int{{34, 17}, {76, 24}, {77, 24}, {80, 24}} {
		title := ansi.Strip(renderWelcomeTitle(size[0], true))
		if lipgloss.Width(title) > size[0] {
			t.Fatalf("title exceeds terminal width %d", size[0])
		}
		for _, frame := range []int{21, welcomeFrames} {
			m.welcomeFrame = frame
			view := ansi.Strip(m.welcomeView(size[0], size[1]))
			for _, row := range strings.Split(title, "\n") {
				ink := strings.TrimSpace(row)
				if ink == "" || !strings.Contains(view, ink) {
					t.Fatalf("incomplete title at %v frame %d", size, frame)
				}
			}
		}
	}
}

func TestWelcomeSupported(t *testing.T) {
	t.Setenv("GOANIME_SKIP_INTRO", "")
	for _, tc := range []struct {
		name            string
		terminal, plain bool
		missing         rune
		want            bool
	}{
		{"compatible", true, false, 0, true},
		{"redirected or ANSI unavailable", false, false, 0, false},
		{"plain mode", true, true, 0, false},
		{"missing upper half block", true, false, '▀', false},
		{"missing lower half block", true, false, '▄', false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			covered := func(r rune) bool {
				if !tc.terminal || tc.plain {
					t.Fatal("font probe called for an ineligible terminal")
				}
				return r != tc.missing
			}
			if got := welcomeSupported(tc.terminal, tc.plain, covered); got != tc.want {
				t.Fatalf("welcomeSupported = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestWelcomeClaimOnResize(t *testing.T) {
	for _, tc := range []struct {
		name    string
		claimed bool
	}{{"first launch", true}, {"already shown or storage unavailable", false}} {
		t.Run(tc.name, func(t *testing.T) {
			m := newSearchHomeModel(SearchHomeOptions{})
			calls := 0
			m.claimWelcome = func() bool {
				calls++
				return tc.claimed
			}
			m.Update(tea.WindowSizeMsg{Width: 33, Height: 17})
			m.Update(tea.WindowSizeMsg{Width: 34, Height: 16})
			if calls != 0 {
				t.Fatal("small window consumed the first launch")
			}
			_, cmd := m.Update(tea.WindowSizeMsg{Width: 34, Height: 17})
			if (cmd != nil) != tc.claimed || (m.welcomeFrame == 1) != tc.claimed {
				t.Fatal("initial frame or timer does not match the claim")
			}
			m.Update(tea.WindowSizeMsg{Width: 33, Height: 17})
			m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			_, cmd = m.Update(welcomeTickMsg{})
			if calls != 1 || m.welcomeFrame != 0 || cmd != nil {
				t.Fatal("resize or stale timer restarted the welcome")
			}
		})
	}
}

func TestTypingBeforeFirstResizeSkipsWelcome(t *testing.T) {
	m := newSearchHomeModel(SearchHomeOptions{})
	m.claimWelcome = func() bool { t.Fatal("typing should cancel the pending claim"); return false }
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if m.input.Value() != "a" || m.welcomeFrame != 0 {
		t.Fatal("typing did not stay on the search screen")
	}
}

func TestClaimWelcomeConcurrentLaunches(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	results := make(chan bool, 8)
	for range cap(results) {
		wg.Go(func() { results <- claimWelcome(dir) })
	}
	wg.Wait()
	close(results)
	winners := 0
	for success := range results {
		if success {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("got %d successful first launches, want 1", winners)
	}
}

func TestClaimWelcomeStorageFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "regular-file")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if claimWelcome(path) {
		t.Fatal("claimed welcome through an invalid config directory")
	}
}

func TestWelcomeSkippedByPreference(t *testing.T) {
	t.Setenv("GOANIME_SKIP_INTRO", "1")
	if welcomeSupported(true, false, func(rune) bool {
		t.Fatal("font probe called with the intro disabled")
		return true
	}) {
		t.Fatal("intro enabled against the user's preference")
	}
}
