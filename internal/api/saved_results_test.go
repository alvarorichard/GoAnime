package api

import (
	"context"
	"errors"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// answerResults makes choose return what pick says, and forgets the saved
// results around the test.
func answerResults(t *testing.T, pick func([]*models.Anime, *tui.ResultsView) (*models.Anime, error)) {
	t.Helper()
	prev := selectInViewFn
	selectInViewFn = func(animes []*models.Anime, _ string, view *tui.ResultsView) (*models.Anime, error) {
		return pick(animes, view)
	}
	reset := func() {
		lastResults.Lock()
		lastResults.saved = nil
		lastResults.Unlock()
	}
	reset()
	t.Cleanup(func() { selectInViewFn = prev; reset() })
}

func noEnrich(*models.Anime) error { return nil }

func TestReopenResultsShowsTheSameListWhereItWasLeft(t *testing.T) {
	var views []tui.ResultsView
	var names []string
	answerResults(t, func(animes []*models.Anime, view *tui.ResultsView) (*models.Anime, error) {
		views = append(views, *view)
		names = nil
		for _, a := range animes {
			names = append(names, a.Name)
		}
		*view = tui.ResultsView{Filter: "f", URL: animes[1].URL}
		return animes[1], nil
	})
	first, err := keepResults("q", "s", []*models.Anime{{Name: "A", URL: "a"}, nil, {Name: "B", URL: "b"}}).choose()
	require.NoError(t, err)
	first.Name, first.URL = "changed while playing", "changed"

	again, err := reopenResults("q", "s", func(a *models.Anime) error { a.Name = "enriched"; return errors.New("offline") })
	require.NoError(t, err, "metadata is optional")
	assert.Equal(t, "enriched", again.Name)
	assert.Equal(t, []string{"A", "B"}, names, "playing a title does not change its row")
	assert.Equal(t, []tui.ResultsView{{}, {Filter: "f", URL: "b"}}, views)
}

func TestReopenResultsOnlyForTheSameSearch(t *testing.T) {
	answerResults(t, func(animes []*models.Anime, _ *tui.ResultsView) (*models.Anime, error) { return animes[0], nil })
	_, err := reopenResults("q", "s", noEnrich)
	require.ErrorIs(t, err, ErrNoSavedResults)
	keepResults("q", "s", []*models.Anime{{Name: "A"}})
	for _, other := range [][2]string{{"other", "s"}, {"q", ""}} {
		_, err = reopenResults(other[0], other[1], noEnrich)
		require.ErrorIs(t, err, ErrNoSavedResults)
	}
}

func TestReopenResultsReportsHowTheUserLeft(t *testing.T) {
	broken := errors.New("broken")
	for given, want := range map[error]error{
		tui.ErrSelectionBack:      ErrBackToSearch,
		tui.ErrSelectionCancelled: ErrSearchAborted,
		broken:                    broken,
	} {
		answerResults(t, func([]*models.Anime, *tui.ResultsView) (*models.Anime, error) { return nil, given })
		keepResults("q", "", []*models.Anime{{Name: "A"}})
		_, err := reopenResults("q", "", noEnrich)
		require.ErrorIs(t, err, want)
	}
}

// A title opened while sources are still answering comes back to the full list.
func TestReopenResultsWaitsForTheSourcesLeftRunning(t *testing.T) {
	var got []*models.Anime
	var at tui.ResultsView
	answerResults(t, func(animes []*models.Anime, view *tui.ResultsView) (*models.Anime, error) {
		got, at = animes, *view
		return animes[0], nil
	})
	early := &models.Anime{Name: "Bleach", Source: "AnimeFire", URL: "https://a/1"}
	rest := make(chan liveOutcome, 1)
	keepRemainingResults(context.Background(), "bleach", "", early, rest)
	rest <- liveOutcome{animes: []*models.Anime{{Name: "Other", Source: "HiAnime", URL: "https://h/2"}, early}}

	_, err := reopenResults("bleach", "", noEnrich)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "Bleach", got[0].Name, "sorted like any search")
	assert.Equal(t, tui.ResultsView{Source: "AnimeFire", URL: "https://a/1"}, at)

	for _, out := range []liveOutcome{{err: errors.New("offline")}, {}} {
		rest := make(chan liveOutcome, 1)
		keepRemainingResults(context.Background(), "bleach", "", early, rest)
		rest <- out
		_, err = reopenResults("bleach", "", noEnrich)
		require.ErrorIs(t, err, ErrNoSavedResults)
	}
}
