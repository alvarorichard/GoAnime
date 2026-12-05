package tui

import (
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestF1PreservesTheActiveEditor(t *testing.T) {
	regPin(t, false)
	home := regHome{}.build()
	retry := newTryModelWithOptions(TryOptions{})
	results, _ := regResScene{}.build(t, regSize{100, 30})
	episodes := newPickerModel(episodeItems(20), PickOptions{Breadcrumb: "Search > Episodes"})
	lists := homeListsScreen(t, hlThreeLists(), 100, 40)
	hlOpenCreate(t, lists)
	store := pkNewLists()
	favorites := pkOpen(t, store)
	regPress(favorites, "enter")
	for _, tt := range []struct {
		name  string
		model tea.Model
		input *textinput.Model
	}{
		{"search", home, &home.input},
		{"retry", retry, &retry.input},
		{"results filter", results, &results.results.FilterInput},
		{"episode filter", episodes, &episodes.entries.FilterInput},
		{"new list on home", lists, &lists.lists.name},
		{"new list from results", favorites, &favorites.picker.input},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, _ = tt.model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
			regPress(tt.model, "type:na?", "left")
			require.Equal(t, "na?", tt.input.Value())
			require.Equal(t, 2, tt.input.Position())
			for _, closeKey := range []string{"f1", "esc"} {
				regPress(tt.model, "f1")
				require.Contains(t, ansi.Strip(tt.model.View().Content), "KEYS")
				_, _ = tt.model.Update(tea.PasteMsg{Content: "pasted"})
				regPress(tt.model, "type:xyz", "enter", closeKey)
				assert.NotContains(t, ansi.Strip(tt.model.View().Content), "KEYS")
				assert.Equal(t, "na?", tt.input.Value())
				assert.Equal(t, 2, tt.input.Position())
			}
			regPress(tt.model, "r")
			assert.Equal(t, "nar?", tt.input.Value())
		})
	}
	assert.Zero(t, store.createCalls)
}

func TestF1OnSourcesKeepsTheSelection(t *testing.T) {
	host := newFakeSources()
	home := homeWithSources(host)
	regPress(home, "ctrl+s", "down")
	row := home.sources.cursor
	regPress(home, "f1", "space", "down")
	assert.Contains(t, ansi.Strip(home.View().Content), "KEYS - SOURCES")
	regPress(home, "esc")
	require.NotNil(t, home.sources)
	assert.Equal(t, row, home.sources.cursor)
	assert.Empty(t, host.saved)
}

func TestF1OnSearchProgressAndSubtitles(t *testing.T) {
	regPin(t, true)
	for _, m := range []tea.Model{newSearchingModel("naruto", nil), newSubtitlesModel(subtitleTestOptions())} {
		_, _ = m.Update(tea.WindowSizeMsg{Width: 45, Height: 20})
		regPress(m, "f1")
		assert.Contains(t, m.View().Content, "KEYS")
		assert.Contains(t, m.View().Content, "close help")
		assert.False(t, regPress(m, "enter", "esc"))
		assert.NotContains(t, m.View().Content, "KEYS")
	}
}
