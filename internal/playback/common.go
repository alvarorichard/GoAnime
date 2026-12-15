package playback

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alvarorichard/Goanime/v2/internal/api"
	"github.com/alvarorichard/Goanime/v2/internal/api/providers/metadata"
	apisource "github.com/alvarorichard/Goanime/v2/internal/api/source"
	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/player"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/util"
)

// alternateSources lists the sources that could still carry a title, excluding
// the one that just failed and any source the search does not reach — turned
// off via GOANIME_DISABLED_SOURCES, or shipped off by default (Goyabu) and not
// opted back in. Suggesting a source the user cannot find in
// the results would only send them looking for it.
//
// TopCine is never offered, and a failing TopCine title counts as StartFlix:
// both play through the same StartFlix panel, so one cannot rescue the other.
func alternateSources(current string) []string {
	if strings.EqualFold(current, string(apisource.TopCine)) {
		current = string(apisource.StartFlix)
	}
	others := make([]string, 0, 4)
	for _, k := range []apisource.SourceKind{apisource.AnimeFire, apisource.Goyabu, apisource.StartFlix} {
		s, ok := apisource.Registered(k)
		if !ok || !apisource.IsSearchEnabled(s.Describe()) {
			continue
		}
		// Source labels are not always the bare kind ("Animefire.io"), so match
		// on the kind as a prefix rather than for equality.
		if strings.HasPrefix(strings.ToLower(current), strings.ToLower(string(k))) {
			continue
		}
		others = append(others, string(k))
	}
	return others
}

// reportEpisodeVideoError tells the user why an episode's video could not be
// had, in the way that fits the cause, before the episode list opens again.
func reportEpisodeVideoError(anime *models.Anime, episodeNumberStr string, videoErr error) {
	switch {
	case errors.Is(videoErr, player.ErrBackToEpisodeSelection):
		// User-initiated: nothing to report.
	case errors.Is(videoErr, player.ErrSourceVideoRemoved):
		// The listing is alive but the media behind it is gone, so trying
		// other episodes of the same title usually fails the same way
		// (issue #203). Say that plainly and point at the only thing that
		// can work — the same title on a different source — instead of
		// printing a raw extraction error the user cannot act on.
		reportSourceVideoRemoved(anime, episodeNumberStr)
	default:
		reportEpisodeLoadFailed(episodeNumberStr, videoErr)
	}
}

// sourceVideoRemovedMessage is what a dead episode says: what happened, and
// the way forward. label names the episode and may be blank.
func sourceVideoRemovedMessage(anime *models.Anime, episodeNumberStr string) (problem, hint string) {
	current := ""
	if anime != nil {
		current = anime.Source
	}
	src := current
	if src == "" {
		src = tui.UIText("this source", "esta fonte")
	}
	label := strings.TrimSpace(episodeNumberStr)
	if label == "" {
		label = tui.UIText("This episode", "Este episódio")
	}
	problem = fmt.Sprintf(tui.UIText("%s is no longer playable on %s: the host deleted the video file (the episode is still listed, the media behind it is gone).", "Não é possível reproduzir %s em %s. O episódio ainda aparece na lista, mas o servidor removeu o vídeo."), label, src)
	if others := alternateSources(current); len(others) > 0 {
		hint = fmt.Sprintf(tui.UIText("Press ESC to leave the episode list and pick the same title from another source: %s.", "Pressione Esc para sair da lista e escolher o mesmo título em outra fonte: %s."), strings.Join(others, ", "))
	} else {
		hint = tui.UIText("Press ESC to leave the episode list and search again.", "Pressione Esc para sair da lista de episódios e buscar novamente.")
	}
	return problem, hint
}

// reportSourceVideoRemoved explains a dead episode in terms the user can act
// on: the source still lists it, the host deleted the file, and the way
// forward is the same title on another source (ESC in the episode list walks
// back to the search results, where the other sources' entries are waiting).
//
// The episode list opens again straight away and covers the terminal, so the
// message goes on that list as well as to the terminal: printed alone it was
// there for a few milliseconds, and the user saw the list come back with no
// word of why (issue #229).
func reportSourceVideoRemoved(anime *models.Anime, episodeNumberStr string) {
	problem, hint := sourceVideoRemovedMessage(anime, episodeNumberStr)
	util.Errorf("%s", problem)
	util.Infof("%s", hint)
	noticeOnNextPicker(problem + " " + hint)
}

// reportEpisodeLoadFailed says why an episode did not load, on the episode list
// it returns to; see reportSourceVideoRemoved for why the terminal alone is not
// enough.
func reportEpisodeLoadFailed(episodeNumberStr string, err error) {
	util.Warnf("Failed to extract video URL: %v", err)
	noticeOnNextPicker(episodeLoadFailedNotice(episodeNumberStr, err))
}

// episodeLoadFailedNotice is the list notice for an episode whose stream could
// not be resolved: the friendly wording when the api layer has one, and the
// way to go on.
func episodeLoadFailedNotice(episodeNumberStr string, err error) string {
	if err == nil {
		return ""
	}
	label := strings.TrimSpace(episodeNumberStr)
	if label == "" {
		label = tui.UIText("This episode", "Este episódio")
	}
	reason := strings.TrimSpace(movieFriendlyErr(err))
	if reason == "" {
		reason = tui.UIText("no reason was given", "a fonte não informou o motivo")
	}
	return fmt.Sprintf(tui.UIText("%s did not load: %s Pick another episode, or press ESC to go back.", "%s não carregou: %s Escolha outro episódio ou pressione Esc para voltar."), label, strings.TrimRight(reason, ". ")+".")
}

// noticeOnNextPicker is the TUI seam the reports write through; tests replace
// it to read back what the user would be told.
var noticeOnNextPicker = tui.NoticeOnNextPicker

// alternateMovieSources lists the movie sources that could still carry the
// title — the movie-side version of alternateSources. StartFlix, TopCine and
// Pobreflix playback all resolve the same panel (and the same fallback ids),
// so a listing is the only thing that differs between them: when this source
// lost the movie's players, the other listing may still carry it, and when
// the panel itself is the problem the message already says to wait — the
// alternates below name where the movie is ALSO listed.
//
// TopCine is never offered and folds into StartFlix: it plays through the
// same panel, so suggesting both reads as two places when there is one.
// Sources turned off by GOANIME_DISABLED_SOURCES are dropped, the same way
// alternateSources drops them.
func alternateMovieSources(current string) []string {
	if strings.EqualFold(current, string(apisource.TopCine)) {
		current = string(apisource.StartFlix)
	}
	others := make([]string, 0, 2)
	for _, k := range []apisource.SourceKind{apisource.StartFlix, apisource.Pobreflix} {
		// Source labels are not always the bare kind ("Animefire.io" exists
		// for anime), so match on the kind as a prefix rather than equality.
		if strings.HasPrefix(strings.ToLower(current), strings.ToLower(string(k))) {
			continue
		}
		s, ok := apisource.Registered(k)
		if !ok || !apisource.IsSearchEnabled(s.Describe()) {
			continue
		}
		others = append(others, string(k))
	}
	return others
}

// movieFriendlyErr picks the user-facing tail of a movie stream failure: the
// api layers rephrase the panel-shaped causes into a plain-language
// friendlyError whose message is all the user needs, while the rest of the
// chain is internal detail only the debug log needs.
func movieFriendlyErr(err error) string {
	if err == nil {
		return ""
	}
	if msg, ok := api.FriendlyMessage(err); ok {
		return msg
	}
	return err.Error()
}

// reportMovieStreamFailed is the movie-side counterpart of the anime flow's
// dead-episode reporting: the failure is printed once, the sources that still
// list the title are named, and the next result screen carries the notice
// above the list — the same title from another source is usually one pick
// away. After this HandleMovie returns to selection, where that list opens.
func reportMovieStreamFailed(anime *models.Anime, err error) {
	util.Warnf("Failed to extract video URL: %v", util.ErrorHandler(err))
	noticeOnNextResults(movieStreamFailedNotice(anime, err))
}

// noticeOnNextResults is the TUI seam reportMovieStreamFailed writes through;
// tests replace it to read back what the user would be told.
var noticeOnNextResults = tui.NoticeOnNextResults

// movieStreamFailedNotice composes the result-screen notice for a movie whose
// stream failed: the api layer's plain-language friendly wording, plus where
// the same movie is still listed. No error, no notice.
func movieStreamFailedNotice(anime *models.Anime, err error) string {
	if err == nil {
		return ""
	}
	base := movieFriendlyErr(err)
	if anime == nil {
		return base
	}
	others := alternateMovieSources(anime.Source)
	if len(others) > 0 {
		base += tui.UIText(" The same movie is also listed on: ", " O mesmo filme também está disponível em: ") + strings.Join(others, ", ") + "."
	}
	return base
}

// Seams for PlayEpisode's two lookups, so a test can drive the failure paths
// without the network.
var (
	videoURLFor    = player.GetVideoURLForEpisodeEnhanced
	episodeDataFor = api.GetEpisodeData
	episodeStatus  = tui.PrintNERVStatus
)

func PlayEpisode(
	ctx context.Context,
	anime *models.Anime,
	episodes []models.Episode,
	episodeNum int,
	episodeURL string,
	episodeNumberStr string,
	discordEnabled bool,
	isPaused *bool,
	animeMutex *sync.Mutex,
) error {
	return playEpisodeIn(ctx, realFlow(), anime, episodes, episodeNum, episodeURL, episodeNumberStr, discordEnabled, isPaused, animeMutex)
}

func playEpisodeIn(
	ctx context.Context,
	env flowEnv,
	anime *models.Anime,
	episodes []models.Episode,
	episodeNum int,
	episodeURL string,
	episodeNumberStr string,
	discordEnabled bool,
	isPaused *bool,
	animeMutex *sync.Mutex,
) error {
	// The executable lookup is independent from stream scraping.  Start it now
	// so the final handoff to mpv never pays filesystem/PATH probing latency.
	player.PreWarmMPVPath()

	animeMutex.Lock()
	anime.Episodes = []models.Episode{{
		Number: episodeNumberStr,
		Num:    episodeNum,
		URL:    episodeURL,
	}}
	animeMutex.Unlock()

	// Find the specific episode to pass to enhanced API (pure sync, no network)
	var currentEpisode *models.Episode
	util.Debug("PlayEpisode searching for episode", "episodeNumberStr", episodeNumberStr, "totalEpisodes", len(episodes))
	for i := range episodes {
		util.Debug("Checking episode", "index", i, "epNumber", episodes[i].Number, "epURL", episodes[i].URL)
		if episodes[i].Number == episodeNumberStr {
			currentEpisode = &episodes[i]
			util.Debug("Found matching episode", "URL", currentEpisode.URL, "DataID", currentEpisode.DataID)
			break
		}
	}

	if currentEpisode == nil {
		// Create episode if not found
		// Sources addressed by a bare id (rather than an episode page URL) key
		// their tracking rows off the anime id.
		episodeURLForCreation := episodeURL
		if len(anime.URL) < 30 && !strings.Contains(anime.URL, "http") && !strings.Contains(anime.URL, "animesdrive") {
			episodeURLForCreation = anime.URL
		}

		currentEpisode = &models.Episode{
			Number: episodeNumberStr,
			Num:    episodeNum,
			URL:    episodeURLForCreation,
		}
	}

	// Fetch episode metadata and stream URL in parallel.
	//
	// 2026-04-28: removed the huh/v2 Bubble Tea spinner that previously
	// wrapped this block. GetVideoURLForEpisodeEnhanced may invoke a
	// tcell-based fuzzyfinder quality picker (AnimeFire's multi-quality
	// response). The Bubble Tea spinner and tcell racing for stdin/stdout
	// caused two user-visible bugs: arrow keys needed multiple presses to
	// register (input contention) and the spinner's redraw clipped the
	// first character of the picker's prompt ("S" of "Select"). A static
	// log line is the smaller evil — animation is a nice-to-have, the
	// picker working is not.
	loading := tui.UIText("Loading episode...", "Carregando episódio…")
	if episodeStatus(fmt.Sprintf("ENTRY PLUG  //  EP.%02d", episodeNum), loading) {
		util.Debug(loading)
	} else {
		util.Info(loading)
	}

	var videoURL string
	var videoErr error
	var episodeDataErr error
	currentEpisodeCopy := currentEpisode
	episodeDataAnime := *anime
	episodeDataAnime.Episodes = append([]models.Episode(nil), anime.Episodes...)

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		// Metadata providers mutate Episodes. Keep that mutation isolated from
		// stream resolution, which concurrently reads and may enrich anime.
		episodeDataErr = episodeDataFor(anime.MalID, episodeNum, &episodeDataAnime)
		if episodeDataErr != nil {
			util.Debugf("Error fetching episode data: %v", episodeDataErr)
		}
	}()

	go func() {
		defer wg.Done()
		videoURL, videoErr = videoURLFor(ctx, currentEpisodeCopy, anime)
	}()

	wg.Wait()
	if episodeDataErr == nil {
		animeMutex.Lock()
		anime.Episodes = append([]models.Episode(nil), episodeDataAnime.Episodes...)
		animeMutex.Unlock()
	}

	// The source failed: the same episode may play from another one.
	if worthTryingElsewhere(ctx, videoErr) {
		altURL, from, tried := videoFromAnotherSource(ctx, anime, episodeNumberStr, episodeNum)
		switch {
		case altURL != "":
			util.Warnf(tui.UIText("Episode %s did not load on %s; playing it from %s.", "O episódio %s não carregou em %s. Reproduzindo por %s."), episodeNumberStr, anime.Source, from)
			videoURL, videoErr = altURL, nil
		case len(tried) > 0:
			util.Infof(tui.UIText("The episode is not available on %s either.", "O episódio também está indisponível em %s."), strings.Join(tried, ", "))
		}
	}

	if videoErr != nil {
		// Any video URL failure means the episode is not available on this source.
		// Route user back to episode selection so they can pick another one.
		reportEpisodeVideoError(anime, episodeNumberStr, videoErr)
		return player.ErrBackToEpisodeSelection
	}

	// Guard against empty or missing durations
	var episodeDuration time.Duration
	if len(episodes) > 0 && episodes[0].Duration > 0 {
		episodeDuration = time.Duration(episodes[0].Duration) * time.Second
	} else {
		episodeDuration = 0
	}
	updater := createUpdater(anime, isPaused, animeMutex, episodeDuration, discordEnabled)

	// Route downloads to the correct directory (anime/ vs movies/) using exact media type
	player.SetExactMediaType(string(anime.MediaType))

	// Store external IDs for Plex/Jellyfin-compatible folder naming
	player.SetMediaMeta(&util.MediaMeta{
		OfficialTitle: anime.OfficialTitle(),
		Year:          anime.Year,
		TMDBID:        anime.TMDBID,
		IMDBID:        anime.IMDBID,
		AnilistID:     anime.AnilistID,
		MalID:         anime.MalID,
	})

	// Enrich anime with AniList metadata for per-episode season resolution.
	// This populates the season map so episodes like Black Clover ep 52 go to
	// Season 02 instead of Season 01.
	// The source and its quality picker have finished. It is now safe
	// to animate while waiting for the independent season lookup.
	lookup := fmt.Sprintf(tui.UIText("Episode %02d · Loading season data", "Episódio %02d · Carregando dados da temporada"), episodeNum)
	tui.RunNERVWait(lookup+"  /  "+anime.Name, func() {
		seasonMap, _ := metadata.NewEnricher().EnrichAnime(ctx, anime)
		player.SetSeasonMap(seasonMap)
	})

	// Update metadata after enrichment (AniList may have populated IDs)
	player.SetMediaMeta(&util.MediaMeta{
		OfficialTitle: anime.OfficialTitle(),
		Year:          anime.Year,
		TMDBID:        anime.TMDBID,
		IMDBID:        anime.IMDBID,
		AnilistID:     anime.AnilistID,
		MalID:         anime.MalID,
	})

	playErr := env.downloadAndPlay(
		videoURL,
		episodes,
		episodeNum,
		anime.URL,
		episodeNumberStr,
		anime.MalID,
		anime.AnilistID,
		updater,
		anime.Name,
		anime.CurrentSeason,
		anime,
	)

	if updater != nil {
		updater.Stop()
	}
	return afterPlayback(anime, episodeNumberStr, playErr)
}

// afterPlayback maps how playback ended: a player that closed because the
// stream never loaded is reported and sends the user back to the episode list.
func afterPlayback(anime *models.Anime, episodeNumberStr string, playErr error) error {
	if errors.Is(playErr, player.ErrStreamNotLoaded) {
		reportStreamNotLoaded(anime, episodeNumberStr)
		return player.ErrBackToEpisodeSelection
	}
	return playErr
}

// reportStreamNotLoaded tells the user the player closed because the stream
// never loaded, on the episode list they return to (issue #229: they were sent
// back to "Watch now", which replayed the same dead address for another
// minute, with no word of why).
func reportStreamNotLoaded(anime *models.Anime, episodeNumberStr string) {
	label := strings.TrimSpace(episodeNumberStr)
	if label == "" {
		label = tui.UIText("This episode", "Este episódio")
	}
	src := tui.UIText("this source", "esta fonte")
	if anime != nil && anime.Source != "" {
		src = anime.Source
	}
	problem := fmt.Sprintf(tui.UIText("%s did not start: the video did not load from %s, so the player closed.", "%s não iniciou. O vídeo não carregou de %s e o reprodutor fechou."), label, src)
	hint := tui.UIText("Try another episode, or press ESC and pick the same title from another source.", "Tente outro episódio ou pressione Esc e escolha o mesmo título em outra fonte.")
	util.Errorf("%s", problem)
	noticeOnNextPicker(problem + " " + hint)
}

func SelectEpisodeWithFuzzy(episodes []models.Episode) (episodeURL, episodeNumber string, episodeIndex int, err error) {
	url, numStr, err := selectEpisodeFunc(episodes)
	if err != nil {
		// If user selected back, return empty values to signal back request
		if errors.Is(err, player.ErrBackRequested) {
			return "", "back", -1, nil
		}
		return "", "", 0, fmt.Errorf("episode selection failed: %w", err)
	}
	epNum, err := strconv.Atoi(extractEpisodeNumberFunc(numStr))
	if err != nil {
		return "", "", 0, fmt.Errorf("error converting episode number: %w", err)
	}
	return url, numStr, epNum, nil
}

func FindEpisodeByNumber(episodes []models.Episode, num int) (episodeURL, episodeNumber string, episodeIndex int, err error) {
	for _, ep := range episodes {
		if epNum, err := strconv.Atoi(player.ExtractEpisodeNumber(ep.Number)); err == nil && epNum == num {
			return ep.URL, ep.Number, num, nil
		}
	}
	log.Printf("Warning: Episode number %d not found. Re-selecting.", num)
	return SelectEpisodeWithFuzzy(episodes)
}
