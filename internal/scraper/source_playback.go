package scraper

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/netx"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/providers/plutotv"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/providers/pobreflix"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/providers/pomfy"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/providers/startflix"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/providers/topcine"
)

// playbackTitles is how many search results a playback probe tries: one title
// without a video is the site's business, several in a row is ours.
const playbackTitles = 3

// DefaultPlaybackQuery returns the search a playback probe starts from. Anime
// sources are asked for a title with hundreds of episodes, so that a listing
// that only breaks past its first page is seen.
func DefaultPlaybackQuery(source ScraperType) string {
	switch source {
	case StartFlixType, TopCineType, PobreflixType, PomfyType, PlutoTVType:
		return DefaultHealthCheckQuery(source)
	default:
		return "one piece"
	}
}

// probeMedia is what a source handed over for one title: the address the player
// would open and the headers it would send.
type probeMedia struct {
	URL     string
	Referer string
	Origin  string
}

// playbackFunc lists a title's episodes and resolves its first one. listed
// reports whether the listing worked, whatever happened afterwards.
type playbackFunc func(ctx context.Context, title *models.Anime) (media probeMedia, listed bool, err error)

// CheckSourcePlayback builds the live adapter for source and probes it from
// search to the first bytes of video.
func CheckSourcePlayback(ctx context.Context, source ScraperType) SourceHealthResult {
	sc, err := NewAdapter(source)
	if err != nil {
		return checkSourceHealthWith(ctx, source, nil, "")
	}
	return checkPlaybackWith(ctx, source, sc, playbackFor(sc), verifyMedia)
}

// checkPlaybackWith is CheckSourcePlayback with its network steps injected.
//
// A source is healthy when one of the first results plays and none of those
// tried failed to list its episodes. Blocked or offline is skipped, as in the
// search probe.
func checkPlaybackWith(ctx context.Context, source ScraperType, sc UnifiedScraper, play playbackFunc,
	verify func(context.Context, probeMedia) error,
) SourceHealthResult {
	query := DefaultPlaybackQuery(source)
	found := checkSourceHealthWith(ctx, source, sc, query)
	if found.Status != SourceHealthHealthy {
		return found
	}
	name, startedAt := found.SourceName, time.Now().Add(-found.Duration)
	result := found

	fail := func(layer string, err error) SourceHealthResult {
		result.Duration = time.Since(startedAt)
		result.Diagnostic = netx.DiagnoseError(name, layer, err)
		result.Description = result.Diagnostic.UserMessage()
		result.Status = SourceHealthFailed
		if result.Diagnostic.ShouldSkipHealthCheck() || errors.Is(err, pobreflix.ErrPlayerSolverMissing) || ctx.Err() != nil {
			result.Status = SourceHealthSkipped
		}
		return result
	}

	titles, err := sc.SearchAnime(query)
	if err != nil {
		return fail("search", err)
	}
	titles = exactTitlesFirst(titles, query)

	var played string
	var broken, blocked error
	for _, title := range titles[:min(len(titles), playbackTitles)] {
		media, listed, err := play(ctx, title)
		if err == nil {
			err = verify(ctx, media)
		}
		switch {
		case err == nil:
			played = title.Name
		case errors.Is(err, netx.ErrMediaOffline):
		default:
			err = fmt.Errorf("%q: %w", title.Name, err)
			skip := netx.DiagnoseError(name, "playback", err).ShouldSkipHealthCheck() || errors.Is(err, pobreflix.ErrPlayerSolverMissing)
			switch {
			case skip:
				blocked = err
			case !listed:
				return fail("episodes", err)
			default:
				broken = err
			}
		}
		// One playing title is enough, once the long one has been listed.
		if played != "" {
			break
		}
	}

	switch {
	case played != "":
		result.Duration = time.Since(startedAt)
		result.Description = fmt.Sprintf("%s plays: %q", name, played)
		return result
	case broken != nil:
		return fail("playback", broken)
	case blocked != nil:
		return fail("playback", blocked)
	default:
		return fail("playback", netx.NewParserError(name, "playback", "no result had a video", nil))
	}
}

// exactTitlesFirst moves the results named exactly as the query to the front,
// so the long-running title is the one tried and not a spin-off.
func exactTitlesFirst(titles []*models.Anime, query string) []*models.Anime {
	out := slices.Clone(titles)
	slices.SortStableFunc(out, func(a, b *models.Anime) int {
		rank := func(t *models.Anime) int {
			if strings.EqualFold(strings.TrimSpace(t.Name), query) {
				return 0
			}
			return 1
		}
		return rank(a) - rank(b)
	})
	return out
}

// playbackFor is the way the app gets from a search result of sc to a stream.
func playbackFor(sc UnifiedScraper) playbackFunc {
	switch a := sc.(type) {
	case *StartFlixAdapter:
		return func(ctx context.Context, t *models.Anime) (probeMedia, bool, error) {
			panel, err := a.client.Panel(ctx, t.URL)
			if err != nil {
				return probeMedia{}, false, err
			}
			return playPanel(ctx, a.client, panel)
		}
	case *TopCineAdapter:
		return func(ctx context.Context, t *models.Anime) (probeMedia, bool, error) {
			title, err := a.client.Title(ctx, t.URL)
			if err != nil {
				return probeMedia{}, false, err
			}
			if title.Kind != topcine.KindSeries {
				// A movie needs its IMDb id, which the api layer looks up.
				return probeMedia{}, true, netx.ErrMediaOffline
			}
			return playPanel(ctx, a.panel, startflix.SeriesPanel(title.TMDBID))
		}
	case *PobreflixAdapter:
		return func(ctx context.Context, t *models.Anime) (probeMedia, bool, error) {
			return playPobreflix(ctx, a, t.URL)
		}
	case *PomfyAdapter:
		return func(ctx context.Context, t *models.Anime) (probeMedia, bool, error) {
			return playPomfy(ctx, a.client, t)
		}
	case *PlutoTVAdapter:
		return func(ctx context.Context, t *models.Anime) (probeMedia, bool, error) {
			episodeURL := t.URL
			if !plutotv.IsMovieURL(t.URL) {
				show, err := a.client.Show(ctx, t.URL)
				if err != nil {
					return probeMedia{}, false, err
				}
				if len(show.Seasons) == 0 || len(show.Seasons[0].Episodes) == 0 {
					return probeMedia{}, false, netx.NewParserError(plutotv.SourceName, "episodes", "series lists no episodes", nil)
				}
				episodeURL = plutotv.EpisodeURL(show.ID, show.Seasons[0].Episodes[0].ID)
			}
			stream, err := a.client.Stream(ctx, episodeURL, "")
			if err != nil {
				return probeMedia{}, true, err
			}
			return probeMedia{URL: plutotv.PlayURL(stream)}, true, nil
		}
	}
	return func(ctx context.Context, t *models.Anime) (probeMedia, bool, error) {
		var episodes []models.Episode
		var err error
		contextual, ok := sc.(ContextualScraper)
		if ok {
			episodes, err = contextual.GetAnimeEpisodesContext(ctx, t.URL)
		} else {
			episodes, err = sc.GetAnimeEpisodes(t.URL)
		}
		if err == nil && len(episodes) == 0 {
			err = netx.NewParserError(scraperDisplayName(sc.GetType()), "episodes", "title lists no episodes", nil)
		}
		if err != nil {
			return probeMedia{}, false, err
		}
		var streamURL string
		var meta map[string]string
		if ok {
			streamURL, meta, err = contextual.GetStreamURLContext(ctx, episodes[0].URL)
		} else {
			streamURL, meta, err = sc.GetStreamURL(episodes[0].URL)
		}
		return probeMedia{URL: streamURL, Referer: meta["referer"], Origin: meta["origin"]}, true, err
	}
}

// playPanel resolves the first episode, or the movie, of a StartFlix panel,
// which TopCine and Pobreflix titles also play through.
func playPanel(ctx context.Context, client *startflix.Client, panel startflix.Panel) (probeMedia, bool, error) {
	playersURL := panel.URL
	if panel.Kind != startflix.KindMovie {
		seasons, err := client.Seasons(ctx, panel)
		if err != nil {
			return probeMedia{}, false, err
		}
		if len(seasons) == 0 || len(seasons[0].Audios()) == 0 {
			return probeMedia{}, false, netx.NewParserError(startflix.SourceName, "episodes", "series lists no episodes", nil)
		}
		playersURL = panel.EpisodeURL(seasons[0].Episodes(seasons[0].Audios()[0])[0].ID)
	}
	stream, err := client.Stream(ctx, playersURL)
	if err != nil {
		return probeMedia{}, true, err
	}
	return probeMedia{URL: stream.URL, Referer: stream.Referer}, true, nil
}

// playPobreflix plays a title's own file when it lists one, and goes through
// the panel when it does not, as the app does.
func playPobreflix(ctx context.Context, a *PobreflixAdapter, titleURL string) (probeMedia, bool, error) {
	title, err := a.client.Title(ctx, titleURL)
	if err != nil {
		return probeMedia{}, false, err
	}
	servers := title.Servers
	if title.Kind == pobreflix.KindSeries && len(title.Seasons) > 0 && len(title.Seasons[0].Episodes) > 0 {
		season := title.Seasons[0]
		data, err := a.client.Episode(ctx, a.client.EpisodeURL(title, season.Number, season.Episodes[0].Number))
		if err != nil {
			return probeMedia{}, false, err
		}
		servers = data.Servers
	}
	if files := pobreflix.DirectServers(servers); len(files) > 0 {
		raw := files[0].URL
		if raw == "" {
			raw = files[0].Download
		}
		return probeMedia{URL: a.client.ResolveDownload(ctx, raw), Referer: a.client.BaseURL() + "/"}, true, nil
	}
	if title.Kind != pobreflix.KindSeries {
		return probeMedia{}, true, netx.ErrMediaOffline
	}
	return playPanel(ctx, a.panel, startflix.SeriesPanel(title.TMDBID))
}

func playPomfy(ctx context.Context, client *pomfy.Client, t *models.Anime) (probeMedia, bool, error) {
	kind, season, episode := pomfy.KindMovie, 0, 0
	id := int64(t.TMDBID)
	if t.MediaType == models.MediaTypeTV {
		kind, season = pomfy.KindSeries, 1
		listing, err := client.Season(ctx, id, season)
		if err != nil {
			return probeMedia{}, false, err
		}
		if len(listing.Episodes) == 0 {
			return probeMedia{}, false, netx.NewParserError(pomfy.SourceName, "episodes", "season lists no episodes", nil)
		}
		episode = listing.Episodes[0].Number
	}
	stream, err := client.ResolveStream(ctx, id, kind, season, episode, client.MoviePlayURL(id))
	if err != nil {
		return probeMedia{}, true, err
	}
	return probeMedia{URL: stream.URL, Referer: stream.Referer}, true, nil
}

// verifyMedia asks for the start of the video the way the player would. A
// playlist is followed to its first variant and first segment: hosts that
// refuse the video often still serve the playlist.
func verifyMedia(ctx context.Context, media probeMedia) error {
	target := media.URL
	for range 3 { // master playlist, media playlist, segment
		body, finalURL, err := fetchHead(ctx, target, media)
		if err != nil {
			return err
		}
		if !bytes.HasPrefix(body, []byte("#EXTM3U")) {
			if target != media.URL || isVideo(body) {
				return nil
			}
			return netx.NewParserError("media", "playback", "the stream URL is not a video", nil)
		}
		next := firstURI(body)
		if next == "" {
			return netx.NewParserError("media", "playback", "empty playlist", nil)
		}
		base, err := url.Parse(finalURL)
		if err != nil {
			return err
		}
		ref, err := base.Parse(next)
		if err != nil {
			return err
		}
		target = ref.String()
	}
	return netx.NewParserError("media", "playback", "playlists nest too deep", nil)
}

// fetchHead reads the first 64 KiB of target and refuses error statuses and
// web pages.
func fetchHead(ctx context.Context, target string, media probeMedia) (body []byte, finalURL string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, http.NoBody)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", netx.UserAgent)
	req.Header.Set("Range", "bytes=0-65535")
	if media.Referer != "" {
		req.Header.Set("Referer", media.Referer)
	}
	if media.Origin != "" {
		req.Header.Set("Origin", media.Origin)
	}
	resp, err := http.DefaultClient.Do(req) // #nosec G704 -- the URL came from the source being probed
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := netx.CheckHTTPStatus(resp, "media"); err != nil {
		return nil, "", err
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, "", err
	}
	if len(body) == 0 || bytes.HasPrefix(bytes.TrimSpace(bytes.ToLower(body)), []byte("<!doctype html")) || bytes.HasPrefix(bytes.TrimSpace(bytes.ToLower(body)), []byte("<html")) {
		return nil, "", netx.NewParserError("media", "playback", "the video address answered with a web page or nothing", nil)
	}
	return body, resp.Request.URL.String(), nil
}

// firstURI is the first line of a playlist that names something to fetch.
func firstURI(playlist []byte) string {
	for line := range strings.Lines(string(playlist)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			return line
		}
	}
	return ""
}

// isVideo reports whether body starts like a container the player opens: MP4,
// Matroska/WebM, MPEG-TS or a DASH manifest.
func isVideo(body []byte) bool {
	switch {
	case len(body) >= 8 && string(body[4:8]) == "ftyp":
		return true
	case bytes.HasPrefix(body, []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return true
	case len(body) > 188 && body[0] == 0x47 && body[188] == 0x47:
		return true
	}
	return bytes.Contains(body[:min(len(body), 512)], []byte("<MPD"))
}
