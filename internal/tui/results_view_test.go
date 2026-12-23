package tui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Issue #218: the result screen reopens on the title that was opened, with its
// version, its page and the filter.
func TestResultsReopenWhereTheyWereLeft(t *testing.T) {
	var animes []*models.Anime
	for i := range 40 {
		for _, source := range []string{"AnimeFire", "HiAnime"} {
			animes = append(animes, &models.Anime{Name: fmt.Sprintf("Show %02d", i), Source: source, URL: fmt.Sprintf("%s/%d", source, i)})
		}
	}
	for _, filter := range []string{"", "Show 3"} {
		view := ResultsView{Filter: filter, Source: "HiAnime", URL: "HiAnime/33"}
		want := view
		chosen, err := selectAnimeInViewRunner(animes, "show", &view, func(model tea.Model) (tea.Model, error) {
			model, _ = model.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
			assert.Contains(t, model.View().Content, "Show 33", "its page is showing")
			model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			return model, nil
		})
		require.NoError(t, err)
		assert.Equal(t, "HiAnime/33", chosen.URL)
		assert.Equal(t, want, view)
	}
}

func TestResultsReopenOnTheFirstRowWhenTheTitleIsGone(t *testing.T) {
	view := ResultsView{Source: "HiAnime", URL: "gone"}
	chosen, err := selectAnimeInViewRunner([]*models.Anime{{Name: "A", URL: "a"}, {Name: "B", URL: "b"}}, "", &view, func(model tea.Model) (tea.Model, error) {
		model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		return model, nil
	})
	require.NoError(t, err)
	assert.Equal(t, "a", chosen.URL)
	assert.Equal(t, ResultsView{URL: "a"}, view)
}
