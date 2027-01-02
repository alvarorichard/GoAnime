package pobreflix

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/alvarorichard/Goanime/v2/internal/scraper/netx"
)

// Since 2026-11-02 the site lists, next to the streambetter player, a
// RedeFlixApi player page (redeflixapi.bar/filme/<tmdb>). It has no Turnstile:
// the page hands every visitor a signed ticket, and the player's own script
// trades it in two POSTs, exactly as a browser does:
//
//  1. <origin>/playback-resolve.php  {ticket, server}  ->  {launchTicket, nextTicket}
//  2. <origin>/playerkys/source.php  {launchTicket}    ->  {url}
//
// "server" is "default" (the dubbed track the page lists) or "legendado". Both
// calls carry the player's own origin, as its script's requests do. Nothing
// here names another site or fakes an embedding page: a request without that
// origin is answered "Origem de reprodução não autorizada".
//
// The host is not hard-coded: the catalog's server list says where the player
// is, and ResolveRedeflix recognizes the format from the page itself.

const (
	playerHTTPTimeout  = 20 * time.Second
	redeflixSourcePath = "/playerkys/source.php"
	redeflixShellPath  = "/playerkys/index.html"
	maxPlayerJSONBytes = 1 << 20
)

// ErrNotRedeflixPlayer means the page is not in the RedeFlixApi format, so the
// caller should keep its usual fallback path.
var ErrNotRedeflixPlayer = errors.New("pobreflix: the player page is not a RedeFlixApi player")

// ErrPlayerRefused is the player answering 403: it will not serve this client,
// so the caller should move on to another server.
var ErrPlayerRefused = errors.New("pobreflix: the player refused the request")

// Stream is one playable file found behind a player page. Referer is the page
// the media endpoint expects, when it needs one.
type Stream struct {
	URL     string
	Referer string
	Audio   Audio
}

var (
	redeflixTicketRe     = regexp.MustCompile(`var\s+playbackResolveTicket\s*=\s*"([A-Za-z0-9._~-]+)"`)
	redeflixResolveURLRe = regexp.MustCompile(`var\s+playbackResolveUrl\s*=\s*"([^"\s]+)"`)
)

// envOpenPlayerHosts lists extra hosts (comma separated) known to serve the
// RedeFlixApi player, for when the site moves it without a release.
const envOpenPlayerHosts = "GOANIME_POBREFLIX_OPEN_PLAYER_HOSTS"

// IsOpenPlayer reports whether rawURL is on a host that serves the RedeFlixApi
// player, which needs no browser check. It is judged by the host name alone,
// with no request, so that a title whose player pages are all behind the
// streambetter check costs nothing. The page's format is still checked by
// ResolveRedeflix itself.
func (c *Client) IsOpenPlayer(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, "redeflix") {
		return true
	}
	for _, h := range strings.Split(os.Getenv(envOpenPlayerHosts), ",") {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" && host == h {
			return true
		}
	}
	return false
}

// redeflixMovedHosts are the hosts the player has lived on, newest first; a
// client built by NewClient asks them when a listed host does not exist.
// The catalog's links lag behind the player: they name a host that no longer
// resolves while the page answers on another.
var redeflixMovedHosts = []string{"redeflixapi.my", "redeflixapi.cfd", "redeflixapi.bar"}

// hostGone reports whether err is a host name that does not resolve.
func hostGone(err error) bool {
	if err == nil {
		return false
	}
	var dns *net.DNSError
	if errors.As(err, &dns) && dns.IsNotFound {
		return true
	}
	return strings.Contains(err.Error(), "no such host")
}

// redeflixAlternatives is pageURL's path on each fallback host other than its
// own, in order.
func redeflixAlternatives(hosts []string, pageURL string) []string {
	u, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil || u.Hostname() == "" {
		return nil
	}
	var out []string
	for _, h := range hosts {
		if strings.EqualFold(u.Hostname(), h) {
			continue
		}
		alt := *u
		alt.Host = h
		out = append(out, alt.String())
	}
	return out
}

// HasOpenPlayer reports whether any listed player page is on such a host.
func (c *Client) HasOpenPlayer(servers []Server) bool {
	for _, s := range GatedServers(servers) {
		if c.IsOpenPlayer(s.URL) {
			return true
		}
	}
	return false
}

// playerResponse is what both RedeFlixApi endpoints answer.
type playerResponse struct {
	URL          string `json:"url"`
	LaunchTicket string `json:"launchTicket"`
	Error        string `json:"error"`
}

// ResolveRedeflix returns the media URL behind a RedeFlixApi player page,
// choosing the track by want. A page in another format yields
// ErrNotRedeflixPlayer without any further request.
func (c *Client) ResolveRedeflix(ctx context.Context, serverURL string, want Audio) (Stream, error) {
	pageURL := strings.TrimSpace(serverURL)
	if pageURL == "" {
		return Stream{}, ErrNotRedeflixPlayer
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return Stream{}, err
	}
	hc := &http.Client{Jar: jar, Timeout: playerHTTPTimeout, Transport: c.playerTransport}

	body, finalURL, status, err := c.fetchPlayerPage(ctx, hc, pageURL, c.base()+"/")
	if hostGone(err) {
		// The catalog still lists the player on a host that no longer exists;
		// the player moves from host to host, so ask where it lives now.
		for _, alt := range redeflixAlternatives(c.movedHosts, pageURL) {
			if body, finalURL, status, err = c.fetchPlayerPage(ctx, hc, alt, c.base()+"/"); !hostGone(err) {
				break
			}
		}
	}
	if err != nil {
		return Stream{}, fmt.Errorf("pobreflix: player page: %w", err)
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return Stream{}, playerStatusError("player page", status)
	}
	m := redeflixTicketRe.FindSubmatch(body)
	if m == nil {
		return Stream{}, ErrNotRedeflixPlayer
	}
	ticket := string(m[1])

	page, err := url.Parse(finalURL)
	if err != nil || page.Host == "" || page.Scheme != "https" && page.Scheme != "http" {
		return Stream{}, ErrNotRedeflixPlayer
	}
	origin := page.Scheme + "://" + page.Host

	// The page names its resolve endpoint; it must be on the page's own host, so
	// a ticket is never sent anywhere else.
	resolveURL := origin + "/playback-resolve.php"
	if r := redeflixResolveURLRe.FindSubmatch(body); r != nil {
		u, perr := url.Parse(string(r[1]))
		if perr != nil || !strings.EqualFold(u.Host, page.Host) {
			return Stream{}, fmt.Errorf("pobreflix: the player names a resolve endpoint on another host")
		}
		resolveURL = u.String()
	}

	server := "default"
	have := AudioDubbed
	switch want {
	case AudioSubtitled:
		server, have = "legendado", AudioSubtitled
	case AudioUnknown:
		have = AudioUnknown
	}

	var step1 playerResponse
	if err := c.postPlayerJSON(ctx, hc, resolveURL, origin, finalURL,
		map[string]string{"ticket": ticket, "server": server}, &step1); err != nil {
		return Stream{}, fmt.Errorf("pobreflix: resolving the %s track: %w", server, err)
	}
	mediaURL := step1.URL
	if mediaURL == "" {
		if step1.LaunchTicket == "" {
			return Stream{}, errors.New("pobreflix: the player answered with neither a media URL nor a launch ticket")
		}
		var step2 playerResponse
		if err := c.postPlayerJSON(ctx, hc, origin+redeflixSourcePath, origin, origin+redeflixShellPath,
			map[string]string{"ticket": step1.LaunchTicket}, &step2); err != nil {
			return Stream{}, fmt.Errorf("pobreflix: opening the %s source: %w", server, err)
		}
		mediaURL = step2.URL
	}
	mu, err := url.Parse(mediaURL)
	if err != nil || mu.Host == "" || mu.Scheme != "https" {
		return Stream{}, errors.New("pobreflix: the player returned no https media URL")
	}
	return Stream{URL: mu.String(), Audio: have}, nil
}

// postPlayerJSON sends one of the player script's own POSTs and decodes the
// JSON answer into out. The server's error text is kept; tickets are not
// echoed anywhere.
func (c *Client) postPlayerJSON(ctx context.Context, hc *http.Client, endpoint, origin, referer string, payload map[string]string, out *playerResponse) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "RedeFlixPlayer")
	req.Header.Set("Origin", origin)
	req.Header.Set("Referer", referer)
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPlayerJSONBytes))
	if err != nil {
		return err
	}
	_ = json.Unmarshal(b, out) // an HTML error page leaves out empty; the status says it
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		if out.Error != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, out.Error)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

// playerStatusError reports a player page's non-2xx answer.
func playerStatusError(page string, status int) error {
	if status == http.StatusForbidden {
		return fmt.Errorf("%w: %s answered HTTP %d", ErrPlayerRefused, page, status)
	}
	return fmt.Errorf("pobreflix: %s answered HTTP %d", page, status)
}

// fetchPlayerPage reads one page with the resolver's own cookie jar, keeping
// the final URL a redirect landed on.
func (c *Client) fetchPlayerPage(ctx context.Context, hc *http.Client, rawURL, referer string) (body []byte, finalURL string, status int, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, rawURL, 0, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept-Language", netx.ChromeAcceptLanguage)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, rawURL, 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err = io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, rawURL, resp.StatusCode, err
	}
	finalURL = rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return body, finalURL, resp.StatusCode, nil
}
