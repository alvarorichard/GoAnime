package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSearchHomeKeepsSelectionVisibleInShortTerminals(t *testing.T) {
	for _, plain := range []bool{false, true} {
		regPin(t, plain)
		m := regHome{continues: true, recents: true, favs: 12}.build()
		resize := func(height int) {
			_, _ = m.Update(tea.WindowSizeMsg{Width: 65, Height: height})
		}
		checkSelection := func(title string) {
			t.Helper()
			view := regRender(m)
			marker := "▶"
			if plain {
				marker = "> "
			}
			for line := range strings.SplitSeq(view, "\n") {
				if strings.HasPrefix(strings.TrimLeft(line, " "), marker) {
					require.Contains(t, line, title)
					return
				}
			}
			t.Fatalf("selection %q is outside the viewport:\n%s", title, view)
		}

		resize(9)
		regPress(m, "down")
		checkSelection("Mukashi Banashi")
		for range 4 {
			regPress(m, "down")
		}
		checkSelection("Heat")
		regPress(m, "end")
		checkSelection("momotarou")
		resize(5)
		checkSelection("momotarou")
		resize(40)
		checkSelection("momotarou")
		assert.Contains(t, regRender(m), "CONTINUE")
		require.True(t, regPress(m, "enter"))
		assert.Equal(t, "momotarou", m.result.Query)
	}
}

func TestShortSearchHomeShowsSuggestionAndKeepsClearPrompt(t *testing.T) {
	regPin(t, false)
	host := &regCalls{err: errors.New("disk full")}
	m := regHome{recents: true, favs: 12, calls: host}.build()
	_, _ = m.Update(tea.WindowSizeMsg{Width: 66, Height: 8})
	regPress(m, "type:na")
	m.suggestions = []HomeSuggestion{{Title: "Naruto"}, {Title: "Nana"}, {Title: "Natsume"}}
	regPress(m, "down", "down", "down")
	assert.Contains(t, regRender(m), "▶   Natsume")

	regPress(m, "esc", "down", "end", "X")
	view := regRender(m)
	assert.Contains(t, view, "Clear all")
	assert.Contains(t, view, "keep")

	regPress(m, "esc", "x")
	view = regRender(m)
	assert.Contains(t, view, "disk full")
	assert.Contains(t, view, "momotarou")
}
