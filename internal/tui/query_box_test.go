package tui

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestSearchFocusMovesBetweenBoxAndRows(t *testing.T) {
	for _, plain := range []bool{false, true} {
		regPin(t, plain)
		home := regHome{continues: true}.build()
		retry := newTryModelWithOptions(tryTestOptions())
		focused, idle, row := "┏━━", "┌──", "▶"
		if plain {
			focused, idle, row = "+==", "+--", "> "
		}
		assert.Contains(t, ansi.Strip(home.searchBox(90)), focused)
		assert.Equal(t, -1, home.sectionCursor(homeRowContinue))
		assert.Contains(t, ansi.Strip(retry.tryBox(90)), focused)
		assert.NotContains(t, ansi.Strip(retry.suggestView(90)), row)

		regPress(home, "down")
		regPress(retry, "down")
		assert.Contains(t, ansi.Strip(home.searchBox(90)), idle)
		assert.Equal(t, 0, home.sectionCursor(homeRowContinue))
		assert.Contains(t, ansi.Strip(retry.tryBox(90)), idle)
		assert.Contains(t, ansi.Strip(retry.suggestView(90)), row)

		regPress(home, "up")
		regPress(retry, "up")
		assert.Contains(t, ansi.Strip(home.searchBox(90)), focused)
		assert.Contains(t, ansi.Strip(retry.tryBox(90)), focused)

		regPress(home, "type:na")
		home.suggestions = []HomeSuggestion{{Title: "Naruto"}}
		regPress(home, "down")
		assert.Contains(t, ansi.Strip(home.searchBox(90)), idle)
		assert.Contains(t, ansi.Strip(home.suggestionsView(90)), row)
	}
}
