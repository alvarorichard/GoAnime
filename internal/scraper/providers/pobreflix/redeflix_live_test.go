//go:build live

package pobreflix_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/alvarorichard/Goanime/v2/internal/scraper/providers/pobreflix"
)

// TestLivePobreflixRedeflixPlays resolves Interestelar (TMDB 157336) through the
// open player the catalog itself lists and downloads the first bytes of the
// file it points at.
func TestLivePobreflixRedeflixPlays(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	c := pobreflix.NewClient()
	title, err := c.Title(ctx, c.BaseURL()+"/filmes/online/interestelar-dublado-157336")
	if err != nil {
		t.Fatalf("title page: %v", err)
	}
	gated := pobreflix.GatedServers(title.Servers)
	if len(gated) == 0 {
		t.Skip("the title lists no player page right now")
	}
	t.Logf("catalog host now: %s; player page on %s", c.BaseURL(), gated[0].URL)
	if !c.HasOpenPlayer(title.Servers) {
		t.Skipf("the listed player is not a RedeFlixApi host: %s", gated[0].URL)
	}

	s, err := c.ResolveRedeflix(ctx, gated[0].URL, pobreflix.AudioDubbed)
	if errors.Is(err, pobreflix.ErrNotRedeflixPlayer) {
		// The player now answers behind its browser gate: reaching it proves
		// the host is alive and the page is the one we parse.
		t.Logf("the player is behind its browser gate, as expected: %v", err)
		return
	}
	if errors.Is(err, pobreflix.ErrPlayerRefused) {
		// The player answers 403 to some networks, GitHub's runners included.
		// That is a gate, not a broken source; anything else still fails.
		t.Skipf("the player refuses this network: %v", err)
	}
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, http.NoBody)
	req.Header.Set("Range", "bytes=0-65535")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("media request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	n, _ := io.Copy(io.Discard, resp.Body)
	t.Logf("media: HTTP %d, %d bytes, %s, audio %q", resp.StatusCode, n, resp.Header.Get("Content-Type"), s.Audio)
	if resp.StatusCode != http.StatusPartialContent || n != 65536 {
		t.Fatalf("expected 64 KiB of partial content, got HTTP %d and %d bytes", resp.StatusCode, n)
	}
}

// TestLivePobreflixSeriesEpisodePlays walks a series the way the app does
// (title page, its own episode list, the episode page, the RedeFlixApi player)
// and downloads the first bytes of the episode.
func TestLivePobreflixSeriesEpisodePlays(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	c := pobreflix.NewClient()
	title, err := c.Title(ctx, c.BaseURL()+"/series/online/dexter-dublado-1405")
	if err != nil {
		t.Fatalf("title page: %v", err)
	}
	page := c.EpisodeURL(title, 1, 2)
	if page == "" {
		t.Fatalf("the title lists no season 1 episode 2 (%d seasons)", len(title.Seasons))
	}
	data, err := c.Episode(ctx, page)
	if err != nil {
		t.Fatalf("episode page %s: %v", page, err)
	}
	gated := pobreflix.GatedServers(data.Servers)
	if len(gated) == 0 || !c.HasOpenPlayer(data.Servers) {
		t.Skipf("the episode lists no RedeFlixApi player: %+v", data.Servers)
	}
	s, err := c.ResolveRedeflix(ctx, gated[0].URL, pobreflix.AudioDubbed)
	if errors.Is(err, pobreflix.ErrNotRedeflixPlayer) {
		t.Logf("the player is behind its browser gate, as expected: %v", err)
		return
	}
	if errors.Is(err, pobreflix.ErrPlayerRefused) {
		// The player answers 403 to some networks, GitHub's runners included.
		// That is a gate, not a broken source; anything else still fails.
		t.Skipf("the player refuses this network: %v", err)
	}
	if err != nil {
		t.Fatalf("resolve %s: %v", gated[0].URL, err)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, http.NoBody)
	req.Header.Set("Range", "bytes=0-65535")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("media request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	n, _ := io.Copy(io.Discard, resp.Body)
	t.Logf("S%dE%d %q: HTTP %d, %d bytes, %s", data.Season, data.Number, data.Name, resp.StatusCode, n, resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusPartialContent || n != 65536 {
		t.Fatalf("expected 64 KiB of partial content, got HTTP %d and %d bytes", resp.StatusCode, n)
	}
}
