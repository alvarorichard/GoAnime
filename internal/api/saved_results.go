package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/util"
)

// ErrNoSavedResults means there is no result list to go back to for a search:
// it has to run again.
var ErrNoSavedResults = errors.New("no saved results for this search")

// savedResults is the result list of a search and where the user was in it, so
// that backing out of a title shows it again without asking every source
// (issue #218). It lives only in memory.
type savedResults struct {
	name, src string
	// ready is closed once animes is set. A title opened before every source
	// answered leaves the others answering in the background.
	ready  chan struct{}
	animes []*models.Anime
	view   tui.ResultsView
}

// lastResults is the list of the last search a title was opened from.
var lastResults struct {
	sync.Mutex
	saved *savedResults
}

// selectInViewFn opens the result screen; tests answer for the user.
var selectInViewFn = tui.SelectAnimeInView

// keepResults makes animes the list to go back to.
func keepResults(name, src string, animes []*models.Anime) *savedResults {
	r := &savedResults{name: name, src: src, ready: make(chan struct{}), animes: copyResults(animes)}
	close(r.ready)
	r.keep()
	return r
}

// keepRemainingResults makes the list to go back to the one the sources are
// still answering, after chosen was opened early.
func keepRemainingResults(ctx context.Context, name, src string, chosen *models.Anime, rest <-chan liveOutcome) {
	r := &savedResults{
		name: name, src: src, ready: make(chan struct{}),
		view: tui.ResultsView{Source: chosen.Source, URL: chosen.URL},
	}
	r.keep()
	go func() {
		defer close(r.ready)
		out := <-rest
		if out.err != nil {
			util.Debug("Search left running did not finish; going back repeats it", "query", name, "err", out.err)
			return
		}
		animes, err := prepareResults(ctx, name, strings.ToLower(strings.TrimSpace(src)), copyResults(out.animes))
		if err == nil {
			r.animes = animes
		}
	}()
}

func (r *savedResults) keep() {
	lastResults.Lock()
	defer lastResults.Unlock()
	lastResults.saved = r
}

// copyResults copies the list and its titles: opening a title fills in its
// metadata, which must not change the row it came from.
func copyResults(animes []*models.Anime) []*models.Anime {
	out := make([]*models.Anime, 0, len(animes))
	for _, a := range animes {
		if a != nil {
			anime := *a
			out = append(out, &anime)
		}
	}
	return out
}

// choose opens the result screen where the user left it.
func (r *savedResults) choose() (*models.Anime, error) {
	return selectInViewFn(copyResults(filterPanelDead(r.animes)), r.name, &r.view)
}

// ReopenResults shows the results of the search for name in src again, with the
// title that was opened highlighted. ErrNoSavedResults means the search has to
// run instead; other errors are those of SearchAnimeEnhanced.
func ReopenResults(name, src string) (*models.Anime, error) {
	return reopenResults(name, src, enrichAnimeData)
}

func reopenResults(name, src string, enrich func(*models.Anime) error) (*models.Anime, error) {
	lastResults.Lock()
	r := lastResults.saved
	lastResults.Unlock()
	if r == nil || r.name != name || r.src != src {
		return nil, ErrNoSavedResults
	}
	select {
	case <-r.ready:
	default:
		runWithSpinner(tui.UIText("Searching for anime...", "Buscando anime…"), func() { <-r.ready })
	}
	if len(r.animes) == 0 {
		return nil, ErrNoSavedResults
	}
	util.Debug("Showing the saved search results", "query", name, "total", len(r.animes))
	anime, err := r.choose()
	switch {
	case errors.Is(err, tui.ErrSelectionBack):
		return nil, ErrBackToSearch
	case errors.Is(err, tui.ErrSelectionCancelled):
		return nil, fmt.Errorf("%w: %w", ErrSearchAborted, err)
	case err != nil:
		return nil, fmt.Errorf("anime selection failed: %w", err)
	}
	util.Debug("Anime selected", "name", anime.Name, "source", anime.Source)
	if err := enrich(anime); err != nil {
		util.Warn("Metadata enrichment unavailable; continuing without it", "anime", anime.Name, "error", err)
	}
	return anime, nil
}
