package animesdigital

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/scraper/netx"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSearchAnimeMergesAudioVariants(t *testing.T) {
	t.Parallel()
	var gotQuery, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("s")
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write(fixture(t, "search_2026_10_09.html"))
	}))
	defer srv.Close()

	c := NewClientForTest(srv.Client(), srv.URL)
	results, err := c.SearchAnime("  one-piece_ ")
	if err != nil {
		t.Fatal(err)
	}
	if gotQuery != "one piece" || gotUA == "" {
		t.Fatalf("request query=%q ua=%q", gotQuery, gotUA)
	}
	if len(results) != 3 {
		t.Fatalf("got %d results, want 3 merged titles", len(results))
	}

	var onePiece, dubbedOnly bool
	for _, anime := range results {
		variants := ParseVariants(anime.URL)
		switch anime.Name {
		case "One Piece":
			onePiece = variants.Subtitled != "" && variants.Dubbed != "" && !strings.Contains(anime.URL, "one-piece-dublado")
		case "One Piece: A Série Dublado":
			dubbedOnly = variants.Subtitled == "" && strings.Contains(variants.Dubbed, "one-piece-a-serie-2")
		}
	}
	if !onePiece || !dubbedOnly {
		t.Fatalf("merged variants not preserved: %+v", results)
	}
}

func TestGetAnimeEpisodesFollowsPaginationAndSorts(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/anime/a/one-piece":
			_, _ = w.Write(fixture(t, "episodes_page_1_2026_10_09.html"))
		case "/anime/b/one-piece-todos-episodios-06/page/2/":
			_, _ = w.Write(fixture(t, "episodes_page_2_2026_10_09.html"))
		case "/anime/b/one-piece-todos-episodios-06/page/3/":
			_, _ = w.Write(fixture(t, "episodes_page_3_2026_10_09.html"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Fixtures contain the dated production host; point their pagination links
	// back at the test server while retaining the real markup shape.
	c := NewClientForTest(&http.Client{Transport: rewriteHost{srv: srv}}, srv.URL)
	episodes, err := c.GetAnimeEpisodes(srv.URL + "/anime/a/one-piece")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Episódio 0", "Episódio 1", "Episódio 1.5", "Episódio 2", "Episódio 3"}
	if len(episodes) != len(want) {
		t.Fatalf("got %d episodes, want %d: %+v", len(episodes), len(want), episodes)
	}
	for i := range want {
		if episodes[i].Number != want[i] {
			t.Errorf("episode %d = %q, want %q", i, episodes[i].Number, want[i])
		}
	}
}

// The site's own pagination links 404 under the new title URL; only the old,
// title-named one paginates.
func TestGetAnimeEpisodesPaginatesThroughTheOldSlug(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		redirectTo string
		want       int
	}{
		"old slug redirects to the listed page": {"/anime/a/blchx004pp", 2},
		"old slug belongs to another title":     {"/anime/a/other", 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/anime/a/blchx004pp":
					_, _ = w.Write([]byte(`<h1>Bleach: Ação!</h1><a href="/video/a/2/">Episódio 2</a><a href="/anime/a/blchx004pp/page/2/">2</a>`))
				case "/anime/a/bleach-acao":
					http.Redirect(w, r, tc.redirectTo, http.StatusMovedPermanently)
				case "/anime/a/other":
					_, _ = w.Write([]byte(`<h1>Other</h1>`))
				case "/anime/a/bleach-acao/page/2/":
					_, _ = w.Write([]byte(`<a href="/video/a/1/">Episódio 1</a>`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			c := NewClientForTest(srv.Client(), srv.URL)

			episodes, err := c.GetAnimeEpisodes(srv.URL + "/anime/a/blchx004pp")
			if len(episodes) != tc.want || (tc.want == 0) != (err != nil) {
				t.Fatalf("episodes = %+v, err = %v; want %d", episodes, err, tc.want)
			}
		})
	}
}

// The site's /page/N/ links 404 for some titles; ?paged=N lists their episodes.
func TestGetAnimeEpisodesPaginatesWithTheQuery(t *testing.T) {
	t.Parallel()
	const first = `<h1>Digimon</h1><a href="/video/a/3/">Episódio 3</a><a href="/anime/a/dgmn%C3%A3/page/3/">3</a>`
	for name, tc := range map[string]struct {
		paged map[string]string
		want  []string
	}{
		"query pages": {map[string]string{
			"2": `<a href="/video/a/2/">Episódio 2</a>`,
			"3": `<a href="/video/a/1/">Episódio 1</a>`,
		}, []string{"Episódio 1", "Episódio 2", "Episódio 3"}},
		"query ignored: an error, not a short list": {map[string]string{"2": first, "3": first}, nil},
		"query empty":  {map[string]string{"2": `<p></p>`, "3": `<p></p>`}, nil},
		"a page fails": {map[string]string{"2": `<a href="/video/a/2/">Episódio 2</a>`}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/anime/a/dgmnã" {
					http.NotFound(w, r)
					return
				}
				body := first
				if n := r.URL.Query().Get("paged"); n != "" {
					if body = tc.paged[n]; body == "" {
						http.NotFound(w, r)
						return
					}
				}
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()

			episodes, err := NewClientForTest(srv.Client(), srv.URL).GetAnimeEpisodes(srv.URL + "/anime/a/dgmn%C3%A3")
			var got []string
			for _, episode := range episodes {
				got = append(got, episode.Number)
			}
			if !slices.Equal(got, tc.want) || (tc.want == nil) != (err != nil) {
				t.Fatalf("episodes = %v, err = %v; want %v", got, err, tc.want)
			}
		})
	}
}

type rewriteHost struct{ srv *httptest.Server }

func (r rewriteHost) RoundTrip(req *http.Request) (*http.Response, error) {
	out := req.Clone(req.Context())
	target := strings.TrimPrefix(r.srv.URL, "http://")
	out.URL.Scheme = "http"
	out.URL.Host = target
	out.Host = target
	return r.srv.Client().Transport.RoundTrip(out)
}

func TestGetEpisodeStreamURLExtractsPlayerOne(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The video host is asked whether the playlist answers before it is
		// handed over (issue #236); here it does.
		if strings.HasSuffix(r.URL.Path, "/index.m3u8") {
			_, _ = w.Write([]byte("#EXTM3U\n#EXTINF:10.000,\nseg-1-v1-a1.webp\n#EXT-X-ENDLIST\n"))
			return
		}
		_, _ = w.Write(fixture(t, "episode_2026_10_09.html"))
	}))
	defer srv.Close()
	c := NewClientForTest(&http.Client{Transport: rewriteHost{srv: srv}}, srv.URL)

	got, err := c.GetEpisodeStreamURL(srv.URL + "/video/a/139026/")
	if err != nil {
		t.Fatal(err)
	}
	want := "https://cdn-s01.mywallpaper-4k-image.net/stream/sv/o/one-piece/1180.mp4/index.m3u8"
	if got != want {
		t.Fatalf("stream = %q, want %q", got, want)
	}
}

func TestGetEpisodeStreamURLExplainsUnsupportedFallback(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><iframe class="metaframe rptss" src="https://animesdigital.org/token/61/bg.mp4?p=2"></iframe></html>`))
	}))
	defer srv.Close()
	c := NewClientForTest(srv.Client(), srv.URL)

	_, err := c.GetEpisodeStreamURL(srv.URL + "/video/a/1/")
	if err == nil || !strings.Contains(err.Error(), "player 2") {
		t.Fatalf("err = %v, want a clear player 2 diagnostic", err)
	}
}

func TestCloudflareChallengeIsNotBypassed(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><head><title>Just a moment...</title></head><body><form id="challenge-form"></form></body></html>`))
	}))
	defer srv.Close()
	c := NewClientForTest(srv.Client(), srv.URL)

	_, err := c.SearchAnimeContext(context.Background(), "naruto")
	if err == nil || !errors.Is(err, netx.ErrSourceUnavailable) || !strings.Contains(err.Error(), "Cloudflare challenge") {
		t.Fatalf("err = %v, want classified Cloudflare failure", err)
	}
}

func TestProductionHostPinned20261009(t *testing.T) {
	t.Parallel()
	if DefaultBase != "https://animesdigital.org" {
		t.Fatalf("AnimesDigital host changed: %s", DefaultBase)
	}
}
