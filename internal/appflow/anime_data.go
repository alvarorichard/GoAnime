package appflow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/alvarorichard/Goanime/v2/internal/api"
	"github.com/alvarorichard/Goanime/v2/internal/api/providers"
	"github.com/alvarorichard/Goanime/v2/internal/models"

	"charm.land/huh/v2"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/util"
)

// Injectable package-level dependencies. Tests swap these via the
// helpers in *_test.go (which serialise on appflowOverrideMu). Production
// callers never touch them.
var (
	// searchEnhancedFn is the underlying search implementation.
	searchEnhancedFn = api.SearchAnimeEnhanced

	// searchWithRetryFn is the per-attempt search used inside SearchAnimeWithRetry.
	searchWithRetryFn = api.SearchAnimeEnhanced

	// reopenResultsFn shows the results of the last search again.
	reopenResultsFn = api.ReopenResults

	// aniListFetchFn fetches AniList metadata for an anime title.
	aniListFetchFn = api.FetchAnimeFromAniList

	// sourceDetailsFetchFn enriches anime with provider-specific details.
	sourceDetailsFetchFn = api.FetchAnimeDetails

	// getAnimeEpisodesEnhancedFn returns the episode list for an anime. It now
	// dispatches through the Model B registry (providers.FetchEpisodes) instead
	// of api's legacy per-source switch.
	getAnimeEpisodesEnhancedFn = func(anime *models.Anime) ([]models.Episode, error) {
		return providers.FetchEpisodes(context.Background(), anime)
	}

	// getAnimeEpisodesLegacyFn returns episodes by URL (legacy API).
	getAnimeEpisodesLegacyFn = api.GetAnimeEpisodes

	// runSpinnerFn wraps a long action in a TUI spinner. Default uses
	// huh.spinner + tui.RunClean. Tests inject a synchronous passthrough.
	runSpinnerFn = defaultRunSpinner

	// promptForNameFn asks the user for a new search name. Default uses
	// huh.NewInput inside tui.RunClean. Tests inject a scripted sequence.
	promptForNameFn = defaultPromptForName

	// openTryScreenFn opens the no-results screen (tela 4). Tests inject a
	// scripted decision; production opens the screen on a terminal and
	// reports it unavailable without one, keeping the legacy prompt path.
	openTryScreenFn = defaultOpenTryScreen
)

// OpenSearchHomeFn opens the SEARCH home screen with the query kept, for
// the retry loop's way back ("edit search", tela 3). The handlers package
// assigns it at init; nil keeps the legacy prompt. Tests inject fakes.
var OpenSearchHomeFn func(query string) (tui.SearchHomeResult, error)

// PendingHomeResult carries a CONTINUE decision out of SearchAnimeWithRetry:
// the loop returns (nil, nil) with it set, and the caller reopens the row.
var PendingHomeResult *tui.SearchHomeResult

// defaultRunSpinner is the production spinner wrapper. It is replaced by
// tests with a synchronous passthrough so the action runs inline.
//
// The spinner is decoration; the action is the work. When there is no terminal
// (tui.ErrNoTTY) or the spinner itself fails, the action has not run, so it is
// run directly here — a non-interactive environment must still make progress.
// sync.Once makes the two paths mutually exclusive, so an action that already
// ran inside the spinner is never repeated.
func defaultRunSpinner(title string, action func()) {
	if !tui.CanShowSpinner() {
		action()
		return
	}
	var once sync.Once
	wrapped := func() { once.Do(action) }

	_ = tui.RunLoading(title, wrapped)

	// No-op when the spinner already ran it; runs it now when it did not.
	wrapped()
}

// defaultPromptForName is the production prompt. Returns the user's input
// trimmed, or an error if cancelled / empty / TTY unavailable.
func defaultPromptForName(_ string) (string, error) {
	// Fail fast without a TTY (see legacyChangeAnime): huh blocks on
	// Windows console input headless instead of erroring like Linux.
	if !tui.HasTerminal() {
		return "", fmt.Errorf("search cancelled by user: %w", api.ErrSearchAborted)
	}
	var newName string
	prompt := huh.NewInput().
		Title(tui.UIText("Search Again", "Buscar novamente")).
		Description(tui.UIText("Enter a new anime name to search for:", "Digite outro nome para buscar")).
		Value(&newName).
		Validate(func(v string) error {
			if len(strings.TrimSpace(v)) < 2 {
				return errors.New(tui.UIText("anime name must be at least 2 characters", "o nome precisa ter pelo menos 2 caracteres"))
			}
			return nil
		})
	if err := tui.RunClean(tui.SingleFieldForm(prompt).Run); err != nil {
		return "", fmt.Errorf("search cancelled by user: %w", api.ErrSearchAborted)
	}
	name := strings.TrimSpace(newName)
	if name == "" {
		return "", fmt.Errorf("search cancelled: empty name provided: %w", api.ErrSearchAborted)
	}
	return name, nil
}

// SearchAnime searches for an anime by name using the globally configured source.
func SearchAnime(name string) (*models.Anime, error) {
	searchStart := time.Now()

	// Use enhanced API with source selection (spinner is inside api.SearchAnimeEnhanced)
	anime, err := searchEnhancedFn(name, util.GlobalSource)
	if err != nil {
		return nil, fmt.Errorf("failed to search for anime: %w", err)
	}

	util.Debugf("[PERF] SearchAnime completed in %v", time.Since(searchStart))
	return anime, nil
}

// SearchAnimeEnhanced - busca em todas as fontes registradas simultaneamente
func SearchAnimeEnhanced(name string) (*models.Anime, error) {
	searchStart := time.Now()

	// Buscar em ambas as fontes (spinner is inside api.SearchAnimeEnhanced)
	anime, err := searchEnhancedFn(name, "")
	if err != nil {
		return nil, fmt.Errorf("failed to search for anime: %w", err)
	}

	util.Debugf("[PERF] SearchAnimeEnhanced completed in %v", time.Since(searchStart))
	return anime, nil
}

// lastSearch is the search that produced the title being played.
var lastSearch struct {
	sync.Mutex
	query, scope string
	set          bool
}

// rememberSearch records query and scope as the search behind the title now
// being played.
func rememberSearch(query, scope string) {
	lastSearch.Lock()
	defer lastSearch.Unlock()
	lastSearch.query, lastSearch.scope, lastSearch.set = query, scope, true
}

// SearchToRepeat is the search to run again when the user backs out of a
// title: the one that produced it. That is not always the one the session
// began with: the title can be changed during playback, and the results screen
// can edit the search. query and scope are what the caller would repeat
// otherwise, and are returned when nothing has been searched yet.
func SearchToRepeat(query, scope string) (repeatQuery, repeatScope string) {
	lastSearch.Lock()
	defer lastSearch.Unlock()
	if !lastSearch.set {
		return query, scope
	}
	return lastSearch.query, lastSearch.scope
}

// resetLastSearch forgets the recorded search, for tests.
func resetLastSearch() {
	lastSearch.Lock()
	defer lastSearch.Unlock()
	lastSearch.query, lastSearch.scope, lastSearch.set = "", "", false
}

// SearchAnimeWithRetry - searches for anime with retry logic on failure
func SearchAnimeWithRetry(name string) (*models.Anime, error) {
	return SearchAnimeWithRetryIn(name, util.GlobalSource)
}

// SearchAnimeWithRetryIn is SearchAnimeWithRetry limited to scope, a source
// kind, or every source when it is empty. The search that finds a title is
// remembered; see SearchToRepeat.
func SearchAnimeWithRetryIn(name, scope string) (*models.Anime, error) {
	return searchUntilChosen(name, scope, searchWithRetryFn)
}

// ReopenResultsIn is the way back from a title: it shows the results it was
// opened from, as they were left, and searches again only when they are not
// there any more. From then on it is SearchAnimeWithRetryIn.
func ReopenResultsIn(name, scope string) (*models.Anime, error) {
	return searchUntilChosen(name, scope, func(name, scope string) (*models.Anime, error) {
		anime, err := reopenResultsFn(name, scope)
		if errors.Is(err, api.ErrNoSavedResults) {
			return searchWithRetryFn(name, scope)
		}
		return anime, err
	})
}

// searchUntilChosen makes the first attempt with first and the following ones,
// after the user changes the search, with a new search.
func searchUntilChosen(name, scope string, first func(name, scope string) (*models.Anime, error)) (*models.Anime, error) {
	search := first
	currentName := name
	loopSource := scope

	for {
		searchStart := time.Now()

		// Attempt to search for anime (spinner is inside api.SearchAnimeEnhanced)
		// Respect user's --source flag (e.g. --source hianime) via GlobalSource
		source := loopSource
		if source != "" {
			util.Debugf("Searching for: %s (source: %s)", currentName, source)
		} else {
			util.Debugf("Searching for: %s (searching all sources)", currentName)
		}
		anime, searchErr := search(currentName, source)
		search = searchWithRetryFn

		if searchErr == nil && anime != nil {
			util.Debugf("[PERF] SearchAnimeWithRetry completed in %v", time.Since(searchStart))
			rememberSearch(currentName, source)
			return anime, nil
		}

		// A deliberate quit (q / Ctrl+C on the result screen) is an exit, not a
		// failed search: stop here instead of claiming nothing was found and
		// re-prompting (issue #203).
		if errors.Is(searchErr, api.ErrSearchAborted) {
			return nil, searchErr
		}

		// Back from the results screen, or from the TRY screen, goes to the
		// SEARCH home screen with the query kept, never to the bare prompt and
		// never out of the program: from there anything can be done.
		back := errors.Is(searchErr, api.ErrBackToSearch)
		if !back {
			// A failed search opens the TRY screen (tela 4), which keeps
			// the query, explains the outcome per source and offers
			// retries: a spelling fix, fewer words, English sources.
			// Without a terminal it falls back to the legacy prompt below.
			decision, err := tryAgain(currentName, loopSource, searchErr)
			switch {
			case err == nil:
				currentName = decision.Query
				loopSource = decision.Scope
				continue
			case errors.Is(err, tui.ErrSelectionBack):
				back = true
			case !errors.Is(err, errTryUnavailable):
				return nil, err
			default:
				reportSearchOutcome(currentName, searchErr)
			}
		}
		if back {
			// A CONTINUE decision travels out via PendingHomeResult with a
			// (nil, nil) return for the caller to reopen.
			hb, err := backToSearchHome(currentName)
			if err == nil {
				if hb.cont != nil {
					PendingHomeResult = hb.cont
					return nil, nil
				}
				currentName, loopSource = hb.query, hb.scope
				continue
			}
			if !errors.Is(err, errTryUnavailable) {
				return nil, err
			}
			util.Info(tui.UIText("Going back to new search...", "Voltando à busca…"))
		}

		util.Info(tui.UIText("Please enter a new search term.", "Digite outro termo de busca."))

		nextName, promptErr := promptForNameFn(currentName)
		if promptErr != nil {
			return nil, promptErr
		}
		currentName = nextName
	}
}

// Where reportSearchOutcome writes; seams for tests.
var (
	reportSearchFailureFn = reportSearchFailure
	searchErrorfFn        = util.Errorf
)

// reportSearchOutcome says why a search found nothing, for the legacy prompt
// that follows when the TRY screen cannot open.
func reportSearchOutcome(query string, searchErr error) {
	var failure *providers.SearchFailure
	switch {
	case errors.As(searchErr, &failure):
		reportSearchFailureFn(query, failure)
	case searchErr == nil || errors.Is(searchErr, api.ErrNoResults):
		// Either every source answered with nothing, or the search
		// returned no error and no anime — both are "not found".
		searchErrorfFn("No anime found with the name: %s", query)
	default:
		// A transport/source failure is not the same as an empty result;
		// saying "no anime found" here hides the real reason.
		searchErrorfFn("Search failed for %q: %v", query, searchErr)
	}
}

// reportSearchFailure prints one short line per source instead of the error
// chain.
//
// The chain is still what travels through the code and lands in the debug log;
// what it is not is something to read. Printed whole it said the same thing
// three times over — the aggregate summary, the per-source diagnostics, and
// then every raw cause again — for a user whose only real question is "is this
// me, the title, or the site?".
func reportSearchFailure(query string, failure *providers.SearchFailure) {
	// "Every source failed" only when every source did.
	//
	// Searching "o-todo-poderoso" on 2026-09-24 had three sources answer
	// normally with no match and one refuse the connection, and said every
	// source failed — which reads as "your install is broken" when the truth is
	// "nobody has this title, and one host is throttling you". Those call for
	// different reactions from the user, so they get different sentences.
	if failure.AllFailed() {
		util.Errorf(tui.UIText("No results for %q — every source failed:", "Nenhum resultado para %q. Todas as fontes falharam:"), query)
	} else {
		util.Errorf(tui.UIText("No results for %q — %d source(s) had no match and %d could not be reached:", "Nenhum resultado para %q. Fontes sem resultados: %d. Fontes inacessíveis: %d."),
			query, failure.Answered(), len(failure.Sources))
	}
	for _, src := range failure.Sources {
		util.Errorf("  %s %s", src.Kind, tui.SourceReasonText(src.Reason))
	}
	if failure.RateLimited() {
		// Says what to DO, and says it in a way that does not invite the retry.
		//
		// The old line ("wait a few minutes") was read as an invitation to try
		// again shortly, and trying again is the one thing that makes it worse:
		// this host's guard is renewed by every request sent during a block.
		// Measured 2026-09-25, /pesquisar stayed refused through three, six and
		// ten minutes of TOTAL silence — and the user searching every ten
		// seconds in between is what kept resetting that clock.
		util.Info(tui.UIText("A source is refusing this network. Every new search restarts its block, so waiting is the fix — about 15 minutes, or switch network/VPN to get it back now.", "Uma fonte bloqueou esta rede e cada busca reinicia o bloqueio. Aguarde cerca de 15 minutos ou troque de rede ou VPN."))
	}
	if !failure.AllFailed() {
		util.Infof(tui.UIText("The sources that did answer simply do not have %q. Try another spelling, or a different title.", "As fontes que responderam não encontraram %q. Tente outra grafia ou outro título."), query)
	}
	util.Debugf("search failure detail: %s", failure.Detail())
}

// FetchAnimeDetails enriches anime with metadata from AniList and/or the
// source provider. Spinner runs around the enrichment via runSpinnerFn.
func FetchAnimeDetails(anime *models.Anime) {
	detailsStart := time.Now()
	runSpinnerFn(tui.UIText("Fetching anime details...", "Carregando detalhes do anime…"), func() {
		fetchAnimeDetailsCore(anime)
	})
	util.Debugf("[PERF] FetchAnimeDetails completed in %v", time.Since(detailsStart))
}

// fetchAnimeDetailsCore is the pure orchestration: branch on source / metadata
// state, dispatch to aniListFetchFn / sourceDetailsFetchFn. Fully testable
// with mocks — no TUI, no time-sensitive code paths.
func fetchAnimeDetailsCore(anime *models.Anime) {
	if anime == nil {
		return
	}
	// For movie/TV catalogs (StartFlix, FlixHQ): skip AniList, enrich from TMDB.
	if anime.HasInteractiveEpisodeFlow() {
		util.Debugf("Skipping AniList enrichment for movie/TV content: %s (source: %s)", anime.Name, anime.Source)
		if err := sourceDetailsFetchFn(anime); err != nil {
			util.Debugf("Failed to enrich content with TMDB: %v", err)
		}
		return
	}

	// The second enricher (sourceDetailsFetchFn, an og:image scrape of the
	// anime page) was only ever reached for AllAnime titles. That source is
	// gone, so AniList is the single enrichment path for anime; movies/TV still
	// take the TMDB branch above.
	if anime.AnilistID <= 0 || anime.MalID <= 0 || anime.ImageURL == "" {
		enrichFromAniList(anime)
		return
	}
	util.Debugf("AniList data already present (ID: %d, MAL: %d), skipping redundant fetch", anime.AnilistID, anime.MalID)
}

// enrichFromAniList fetches AniList metadata via aniListFetchFn and applies
// it to the anime. Errors are logged at debug level and ignored — the call
// site treats AniList as best-effort.
func enrichFromAniList(anime *models.Anime) {
	aniListInfo, err := aniListFetchFn(anime.Name)
	if err != nil {
		util.Debugf("Failed to fetch from AniList: %v", err)
		return
	}
	anime.AnilistID = aniListInfo.Data.Media.ID
	anime.MalID = aniListInfo.Data.Media.IDMal
	anime.Details = aniListInfo.Data.Media
	if cover := aniListInfo.Data.Media.CoverImage.Large; cover != "" {
		anime.ImageURL = cover
	}
	util.Debugf("Anime enriched with AniList data - ID: %d, MAL: %d", anime.AnilistID, anime.MalID)
}

// GetAnimeEpisodes fetches the episode list for the given anime from its source.
// FlixHQ content bypasses the spinner since it has its own UI interactions.
func GetAnimeEpisodes(anime *models.Anime) ([]models.Episode, error) {
	episodesStart := time.Now()

	var episodes []models.Episode
	var fetchErr error

	// No spinner when the fetch can open its own UI (season-selection
	// fuzzyfinder): a spinner animating over the finder eats the prompt text
	// and corrupts terminal state. HasInteractiveEpisodeFlow matches StartFlix
	// by source because its listing always runs the season and audio pickers.
	if anime.HasInteractiveEpisodeFlow() {
		episodes, fetchErr = getAnimeEpisodesEnhancedFn(anime)
	} else {
		runSpinnerFn(tui.UIText("Loading episodes...", "Carregando episódios…"), func() {
			episodes, fetchErr = getAnimeEpisodesEnhancedFn(anime)
		})
	}

	if fetchErr != nil {
		return nil, fmt.Errorf("failed to fetch episodes: %w", fetchErr)
	}
	if len(episodes) == 0 {
		return nil, fmt.Errorf("the selected anime does not have episodes on the server")
	}

	util.Debugf("[PERF] GetAnimeEpisodes completed in %v", time.Since(episodesStart))
	return episodes, nil
}

// GetAnimeEpisodesLegacy is the URL-based compatibility shim.
func GetAnimeEpisodesLegacy(url string) ([]models.Episode, error) {
	episodesStart := time.Now()

	var episodes []models.Episode
	var fetchErr error

	runSpinnerFn(tui.UIText("Loading episodes...", "Carregando episódios…"), func() {
		episodes, fetchErr = getAnimeEpisodesLegacyFn(url)
	})

	if fetchErr != nil {
		return nil, fmt.Errorf("failed to fetch episodes: %w", fetchErr)
	}
	if len(episodes) == 0 {
		return nil, fmt.Errorf("the selected anime does not have episodes on the server")
	}

	util.Debugf("[PERF] GetAnimeEpisodesLegacy completed in %v", time.Since(episodesStart))
	return episodes, nil
}
