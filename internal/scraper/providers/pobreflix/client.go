package pobreflix

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/netx"
	"github.com/alvarorichard/Goanime/v2/internal/util"
)

const (
	// DefaultBase is the catalog host. The site moves between mirror domains
	// (.sale is dead; .cv now redirects to pobreflixtvfree.cc as of 2026-11-23,
	// and the client follows such a redirect), so GOANIME_POBREFLIX_URL can
	// repoint this without waiting for a release.
	DefaultBase = "https://pobreflixtvfree.cc"

	// userAgent describes a current Chrome, matching the TLS fingerprint
	// util.NewFastClient presents. Neither the site nor its player checked it
	// on 2026-10-24.
	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"

	maxBodyBytes = 16 << 20 // current sitemap-movies.xml is ~2.6 MB; headroom for growth
)

// Client talks to Pobreflix: the sitemap-backed search corpus and the title
// pages. It owns the corpus so the index is built once and shared.
type Client struct {
	http       *http.Client
	baseMu     sync.RWMutex
	baseURL    string // the catalog host; followed to a mirror by followMirror
	playerBase string
	// movedHosts are the hosts the RedeFlixApi player may have moved to; empty
	// in tests, which must not reach the network.
	movedHosts []string
	userAgent  string
	maxRetries int
	retryDelay time.Duration
	// playerTransport carries the player-gate requests. The player host runs
	// on Cloudflare and its worker answers the shared Chrome-impersonating
	// TLS fingerprint with a bare HTTP 500 (measured 2026-11-01), so
	// production sends the player over netx's SSRF-safe plain transport and
	// describes itself as userAgent; the site's catalog keeps the shared
	// fingerprint. Tests leave it nil and use net/http's own transport.
	playerTransport http.RoundTripper

	// search is the sitemap-backed index, built lazily when the site's own
	// search API misses and cached on disk across runs.
	search corpus
	// apiEnabled lets production ask the site's /api catalog first; tests
	// pin the sitemap corpus so their request counts stay deterministic.
	apiEnabled bool
	titles     sync.Map // title page URL -> Title
	episodes   sync.Map // episode page URL -> EpisodeData
}

// NewClient builds a client. It loads the corpus cache from disk (cheap — it
// is the search's warm path) but performs no network I/O.
func NewClient() *Client {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("GOANIME_POBREFLIX_URL")), "/")
	if base == "" {
		base = DefaultBase
	}
	c := &Client{
		http:            util.NewFastClient(),
		baseURL:         base,
		playerBase:      playerBaseFromEnv(),
		movedHosts:      redeflixMovedHosts,
		playerTransport: netx.SafeScraperTransport(playerHTTPTimeout),
		userAgent:       userAgent,
		maxRetries:      2,
		retryDelay:      400 * time.Millisecond,
		apiEnabled:      true,
	}
	c.search.cachePath, _ = corpusCachePath()
	c.search.loadCache(c.base())
	return c
}

// NewClientForTest points a client at a test server; the corpus cache lives
// in cachePath (tests pass a t.TempDir() file) so suite runs never fight over
// the user's cache.
func NewClientForTest(hc *http.Client, baseURL, cachePath string) *Client {
	return &Client{
		http:       hc,
		baseURL:    strings.TrimRight(baseURL, "/"),
		playerBase: playerBaseFromEnv(),
		userAgent:  userAgent,
		search:     corpus{cachePath: cachePath},
	}
}

var (
	sharedOnce   sync.Once
	sharedClient *Client
)

// Shared returns the process-wide client, so the search corpus is built once
// and the title cache is shared between the search adapter and the playback
// path.
func Shared() *Client {
	sharedOnce.Do(func() { sharedClient = NewClient() })
	return sharedClient
}

// BaseURL is the catalog host this client searches.
func (c *Client) BaseURL() string { return c.base() }

func (c *Client) base() string {
	c.baseMu.RLock()
	defer c.baseMu.RUnlock()
	return c.baseURL
}

// mirrorOf reports the origin to adopt when a request to base ended on final.
// The site moves between mirror domains (.sale, .gay, .cam, .christmas) and
// leaves redirects behind, so the client follows one instead of paying a hop on
// every request. It adopts only a host whose first label is the same
// ("pobreflixtv"), on the same scheme: a redirect to anything else is a
// redirect, never a new catalog.
func mirrorOf(base string, final *url.URL) (string, bool) {
	b, err := url.Parse(base)
	if err != nil || final == nil || b.Hostname() == "" || final.Hostname() == "" {
		return "", false
	}
	if final.Scheme != b.Scheme || strings.EqualFold(final.Host, b.Host) {
		return "", false
	}
	first := func(h string) string { return strings.ToLower(strings.SplitN(h, ".", 2)[0]) }
	if first(final.Hostname()) != first(b.Hostname()) {
		return "", false
	}
	return final.Scheme + "://" + final.Host, true
}

// followMirror makes the catalog host the one a redirect of a catalog request
// ended on, when mirrorOf accepts it. The common case — no redirect — costs a
// read lock; only a real move takes the write lock, once.
func (c *Client) followMirror(requested *url.URL, resp *http.Response) {
	c.baseMu.RLock()
	current := c.baseURL
	c.baseMu.RUnlock()
	b, err := url.Parse(current)
	if err != nil || requested == nil || !strings.EqualFold(requested.Host, b.Host) {
		return // not a request to the catalog itself (the player, a CDN)
	}
	next, ok := mirrorOf(current, resp.Request.URL)
	if !ok {
		return
	}
	c.baseMu.Lock()
	if c.baseURL != current { // another request moved it first
		c.baseMu.Unlock()
		return
	}
	c.baseURL = next
	c.baseMu.Unlock()
	util.Debug("Pobreflix moved to a mirror domain", "from", current, "to", next)
	c.search.rehost(current, next)
}

// rehostedURL returns the request to repeat on the host a mirror redirect led
// to, when the redirect dropped the query string: the original path and query
// on the new origin. It accepts only what mirrorOf accepts, a mirror of the
// same site, so a redirect to anything else is never followed with the query.
func rehostedURL(requested, final *url.URL) (string, bool) {
	if requested == nil || final == nil || requested.RawQuery == "" || final.RawQuery != "" {
		return "", false
	}
	origin, ok := mirrorOf(requested.Scheme+"://"+requested.Host, final)
	if !ok {
		return "", false
	}
	return origin + requested.RequestURI(), true
}

// isRedirectLoop reports whether a request failed because the site redirected
// it in a circle, which the HTTP client gives up on with ErrUseLastResponse.
func isRedirectLoop(err error) bool {
	return err != nil && (errors.Is(err, http.ErrUseLastResponse) ||
		strings.Contains(err.Error(), http.ErrUseLastResponse.Error()) ||
		strings.Contains(err.Error(), "stopped after 10 redirects"))
}

type getOptions struct {
	referer string
	accept  string
	// rehosted marks the second try of a request whose first answer came from
	// a mirror redirect that dropped the query; it never rehosts twice.
	rehosted bool
}

func (c *Client) get(ctx context.Context, rawURL string, opt getOptions) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(c.retryDelay * time.Duration(attempt)):
			}
		}
		body, retry, err := c.getOnce(ctx, rawURL, opt)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry || ctx.Err() != nil {
			break
		}
		util.Debug("Pobreflix request failed, retrying", "url", rawURL, "attempt", attempt+1, "err", err)
	}
	return nil, lastErr
}

func (c *Client) getOnce(ctx context.Context, rawURL string, opt getOptions) (body []byte, retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept-Language", netx.ChromeAcceptLanguage)
	if opt.accept != "" {
		req.Header.Set("Accept", opt.accept)
	} else {
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	}
	if opt.referer != "" {
		req.Header.Set("Referer", opt.referer)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		// A redirect loop answers the same way every time: retrying it only
		// makes the caller wait.
		return nil, ctx.Err() == nil && !isRedirectLoop(err), err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err = io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, true, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		c.followMirror(req.URL, resp)
		if next, ok := rehostedURL(req.URL, resp.Request.URL); ok && !opt.rehosted {
			// The old mirror redirected to the new one and left the query
			// behind, so what answered is the bare endpoint's reply ("[]" for
			// a search), not this request's. Ask the new mirror directly.
			opt.rehosted = true
			util.Debug("Pobreflix mirror redirect dropped the query, asking the new host", "url", req.URL.String(), "to", next)
			return c.getOnce(ctx, next, opt)
		}
		return body, false, nil
	}
	return nil, resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests,
		netx.NewHTTPStatusError(SourceName, "http", resp.StatusCode)
}

func (c *Client) getDocument(ctx context.Context, rawURL string, opt getOptions) (*goquery.Document, error) {
	body, err := c.get(ctx, rawURL, opt)
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, netx.NewParserError(SourceName, "title", "unreadable HTML", err)
	}
	return doc, nil
}

// sitemapShardRe names a video shard inside the old sitemap index. The site
// generated the file names; the numeric suffix orders them.
var sitemapShardRe = regexp.MustCompile(`file=((?:[a-z0-9_]+_)?videobox_Video_\d+)`)

// currentSitemapRe names a current content sitemap. The site publishes one
// movie and one series file (and, on busier weeks, numbered continuations).
//
// The WordPress rebuild of 2026-11-23 names them per post type and year:
// /sitemap-posttype-filme.2026.xml and /sitemap-posttype-serie.2026.xml.
var currentSitemapRe = regexp.MustCompile(`(?i)/sitemap-(?:posttype-)?(movies|filmes|filme|series|serie)(?:[-.](\d+))?\.xml$`)

// sitemapShards lists the content sitemaps the index publishes. The current
// site replaced the old sitemap.php?file=… shards with two large
// sitemap-movies.xml / sitemap-series.xml files; both layouts are supported so
// a mirror still running the old theme keeps working.
func (c *Client) sitemapShards(ctx context.Context) ([]shard, error) {
	body, err := c.get(ctx, c.base()+"/sitemap.php", getOptions{
		accept: "text/xml,application/xml,text/html,*/*;q=0.8",
	})
	if err == nil {
		seen := map[string]bool{}
		var out []shard
		for _, m := range locRe.FindAllStringSubmatch(string(body), -1) {
			name := sitemapShardRe.FindStringSubmatch(m[1])
			if len(name) < 2 || seen[name[1]] {
				continue
			}
			seen[name[1]] = true
			out = append(out, shard{name: name[1], url: c.base() + "/sitemap.php?file=" + name[1]})
		}
		if len(out) > 0 {
			sortShards(out)
			return out, nil
		}
	}

	body, err = c.get(ctx, c.base()+"/sitemap.xml", getOptions{
		accept: "text/xml,application/xml,text/html,*/*;q=0.8",
	})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []shard
	for _, m := range locRe.FindAllStringSubmatch(string(body), -1) {
		loc := strings.TrimSpace(m[1])
		name := currentSitemapRe.FindStringSubmatch(pathOfURL(loc))
		if len(name) < 2 {
			continue
		}
		order := 1
		if strings.EqualFold(name[1], "series") || strings.EqualFold(name[1], "serie") {
			order = 2
		}
		if len(name) > 2 && name[2] != "" {
			if n, err := strconv.Atoi(name[2]); err == nil {
				order = order*1000 + n
			}
		}
		key := name[1]
		if len(name) > 2 && name[2] != "" {
			key += "-" + name[2]
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, shard{name: key, url: loc, order: order})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("pobreflix: sitemap lists no movie/series files")
	}
	sortShards(out)
	return out, nil
}

// sortShards orders by the numeric suffix, deterministically.
func sortShards(shards []shard) {
	sort.Slice(shards, func(i, j int) bool { return shards[i].number() < shards[j].number() })
}

// Search ranks the catalog against the query. Hyphens and underscores become
// spaces: CLI arguments arrive slugged ("todo-poderoso").
//
// The first search builds the corpus: the sitemap index, then every shard,
// bounded-parallel. The corpus is cached on disk; within the refresh window a
// search costs nothing, after it only the shards missing from the index are
// re-fetched. A build that runs out of deadline keeps what it fetched — the
// partial index is searchable already, so the error never defeats a result.
func (c *Client) Search(ctx context.Context, query string) ([]Media, error) {
	q := strings.Join(strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(query)), " ")
	if q == "" {
		return nil, nil
	}
	// The site's own catalog API answers in one request and carries the
	// record's real name, which the sitemap corpus can only approximate from
	// the slug. Production asks it first; tests pin the corpus instead so
	// their request counts stay deterministic.
	if c.apiEnabled {
		if results, err := c.buscaSearch(ctx, q); err != nil {
			util.Debug("Pobreflix busca failed, trying the catalog API", "err", err)
		} else if len(results) > 0 {
			return results, nil
		}
		if results, err := c.apiSearch(ctx, q); err != nil {
			util.Debug("Pobreflix catalog API failed, falling back to the sitemap corpus", "err", err)
		} else if len(results) > 0 {
			return results, nil
		}
	}
	if c.search.fresh() {
		return c.search.rank(q), nil
	}
	// Build or resume. A finished build (or an old cache carrying entries)
	// is searched this round; a cold cache that learned nothing is an error
	// the registry reports to the TRY screen.
	err := c.search.refresh(ctx, c)
	results := c.search.rank(q)
	if len(results) > 0 || err == nil {
		c.search.saveCache()
	}
	if len(results) == 0 && err != nil && !c.search.hasEntries() {
		return nil, err
	}
	return results, nil
}

// catalogResponse is the /api?action=catalog envelope.
type catalogResponse struct {
	Type  string         `json:"type"`
	Total int            `json:"total"`
	Items []embeddedItem `json:"items"`
}

// apiSearch asks the site's own catalog for movies and series. It is the
// authoritative name source; a failure of either half does not discard the
// other.
func (c *Client) apiSearch(ctx context.Context, query string) ([]Media, error) {
	type outcome struct {
		kind  MediaKind
		items []embeddedItem
		err   error
	}
	types := []struct {
		param string
		kind  MediaKind
	}{
		{"movie", KindMovie},
		{"series", KindSeries},
	}
	ch := make(chan outcome, len(types))
	for _, t := range types {
		go func(param string, kind MediaKind) {
			items, err := c.catalog(ctx, param, query)
			ch <- outcome{kind: kind, items: items, err: err}
		}(t.param, t.kind)
	}

	var (
		out     []Media
		lastErr error
		seen    = map[string]bool{}
	)
	for range types {
		res := <-ch
		if res.err != nil {
			lastErr = res.err
			continue
		}
		for _, item := range res.items {
			slug := strings.TrimSpace(item.Slug)
			if slug == "" {
				continue
			}
			path := "/filme/"
			if res.kind == KindSeries {
				path = "/serie/"
			}
			rawURL := c.base() + path + url.PathEscape(slug) + ".html"
			if seen[rawURL] {
				continue
			}
			seen[rawURL] = true
			title := strings.Join(strings.Fields(item.Name), " ")
			if title == "" {
				title = slugToTitle(displaySlug(slug))
			}
			out = append(out, Media{
				Title:   title,
				URL:     rawURL,
				Kind:    res.kind,
				Audio:   audioFromEmbedded(item.Audio),
				VideoID: item.InternalID,
			})
		}
	}
	if len(out) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, nil
	}
	sort.SliceStable(out, func(i, j int) bool {
		si := models.RelevanceScore(query, out[i].Title, "")
		sj := models.RelevanceScore(query, out[j].Title, "")
		if si != sj {
			return si > sj
		}
		if out[i].Audio != out[j].Audio {
			return out[i].Audio == AudioDubbed
		}
		return out[i].VideoID > out[j].VideoID
	})
	if len(out) > maxSearchResults {
		out = out[:maxSearchResults]
	}
	return out, nil
}

// catalog reads one /api?action=catalog page.
func (c *Client) catalog(ctx context.Context, kind, query string) ([]embeddedItem, error) {
	params := url.Values{}
	params.Set("action", "catalog")
	params.Set("type", kind)
	params.Set("limit", strconv.Itoa(maxSearchResults))
	params.Set("sort", "recent")
	params.Set("search", query)
	body, err := c.get(ctx, c.base()+"/api?"+params.Encode(), getOptions{
		accept:  "application/json",
		referer: c.base() + "/",
	})
	if err != nil {
		return nil, err
	}
	var resp catalogResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, netx.NewParserError(SourceName, "search", "unreadable catalog JSON", err)
	}
	return resp.Items, nil
}

// Title reads a title page. Cached per page: the search opens one page for
// the TMDB id and the episode-name fills may open it again.
func (c *Client) Title(ctx context.Context, pageURL string) (Title, error) {
	if t, ok := c.titles.Load(pageURL); ok {
		return t.(Title), nil
	}
	doc, err := c.getDocument(ctx, pageURL, getOptions{referer: c.base() + "/"})
	if err != nil {
		return Title{}, err
	}
	t, ok := parseTitle(doc, pageURL)
	if !ok {
		return Title{}, ErrNoTitle
	}
	t.Servers = c.absolutizeServers(t.Servers)
	c.titles.Store(pageURL, t)
	util.Debug("Pobreflix title", "page", pageURL, "kind", t.Kind, "video", t.VideoID, "tmdb", t.TMDBID,
		"direct", t.HasDirect(), "servers", len(t.Servers), "seasons", len(t.Seasons))
	return t, nil
}

// Episode reads a current-site episode page: the series it belongs to, its
// slot and the playable files the page embeds.
func (c *Client) Episode(ctx context.Context, pageURL string) (EpisodeData, error) {
	if e, ok := c.episodes.Load(pageURL); ok {
		return e.(EpisodeData), nil
	}
	doc, err := c.getDocument(ctx, pageURL, getOptions{referer: c.base() + "/"})
	if err != nil {
		return EpisodeData{}, err
	}
	raw, ok := embeddedEpisodeData(doc)
	if !ok {
		data, v3 := parseV3Episode(doc, pageURL)
		if !v3 {
			return EpisodeData{}, ErrNoEpisode
		}
		data.Servers = c.absolutizeServers(data.Servers)
		c.episodes.Store(pageURL, data)
		return data, nil
	}
	series := titleFromEmbeddedItem(raw.Series, KindSeries, pageURL)
	series.Audio = audioFromEmbedded(raw.Episode.Audio)
	if series.Audio == AudioUnknown {
		series.Audio = audioFromEmbedded(raw.Series.Audio)
	}
	ep := EpisodeData{
		Series:  series,
		Season:  raw.Episode.Season,
		Number:  raw.Episode.Episode,
		Name:    strings.Join(strings.Fields(raw.Episode.Title), " "),
		Servers: c.absolutizeServers(serversFromEmbedded(raw.Servers)),
	}
	c.episodes.Store(pageURL, ep)
	util.Debug("Pobreflix episode", "page", pageURL, "season", ep.Season, "episode", ep.Number, "servers", len(ep.Servers))
	return ep, nil
}

// EpisodeURL builds the current site's episode-page URL from a series title.
func (c *Client) EpisodeURL(t Title, season, episode int) string {
	if s, ok := t.Season(season); ok {
		for _, e := range s.Episodes {
			if e.Number == episode && e.URL != "" {
				return e.URL
			}
		}
	}
	path := t.EpisodePath(season, episode)
	if path == "" {
		return ""
	}
	return c.base() + path
}

// absolutizeServers resolves the site's relative download endpoints against
// the catalog host. Movie files are already absolute R2 URLs.
func (c *Client) absolutizeServers(servers []Server) []Server {
	for i := range servers {
		servers[i].URL = c.absoluteURL(servers[i].URL)
		servers[i].Download = c.absoluteURL(servers[i].Download)
	}
	return servers
}

// absoluteURL resolves one URL against the catalog host.
func (c *Client) absoluteURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.Contains(raw, "://") {
		return raw
	}
	if strings.HasPrefix(raw, "//") {
		if u, err := url.Parse(c.base()); err == nil {
			return u.Scheme + ":" + raw
		}
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	return c.base() + raw
}

// ResolveDownload follows an episode's download endpoint to its final media
// URL. The endpoint answers 302; when it does not, the endpoint itself is
// returned (mpv and the downloader follow redirects on their own).
func (c *Client) ResolveDownload(ctx context.Context, rawURL string) string {
	rawURL = c.absoluteURL(rawURL)
	if rawURL == "" {
		return ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, http.NoBody)
	if err != nil {
		return rawURL
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept-Language", netx.ChromeAcceptLanguage)
	req.Header.Set("Referer", c.base()+"/")
	resp, err := c.http.Do(req)
	if err != nil {
		return rawURL
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		if loc := strings.TrimSpace(resp.Header.Get("Location")); loc != "" {
			return c.absoluteURL(loc)
		}
	}
	if resp.Request != nil && resp.Request.URL != nil {
		if final := resp.Request.URL.String(); final != "" && final != rawURL {
			return final
		}
	}
	return rawURL
}
