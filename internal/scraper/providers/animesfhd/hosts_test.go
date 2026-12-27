package animesfhd

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAlternateURL(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ raw, want string }{
		{"https://animesfhd.org/episod/22882", "https://animesfhd.net/episod/22882"},
		{"https://animesfhd.net/episod/22882", "https://animesfhd.org/episod/22882"},
		{"https://animesfhd.net.evil.example/episod/1", ""},
		{"http://animesfhd.net/episod/1", ""},
		{"https://other.example/?u=https://animesfhd.net/episod/1", ""},
		{"https://animesfhd.org", ""},
		{"", ""},
	} {
		got, ok := AlternateURL(tc.raw)
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("AlternateURL(%q) = %q, %v; want %q", tc.raw, got, ok, tc.want)
		}
	}
}

func TestLegacyHostPages(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/series/7":
			_, _ = w.Write([]byte(`{"series":{"id":7,"category":"legendado"},"episodes":[{"id":9,"episode_number":1}]}`))
		case "/api/episodes/9":
			_, _ = w.Write([]byte(`{"episode":{"id":9},"sources":[{"url":"/video.mp4","kind":"file","native_video":true}]}`))
		case "/video.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte("0"))
		default:
			t.Errorf("unexpected request: %s", r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := NewClientForTest(srv.Client(), srv.URL)

	// The ID comes from the old link; the request and the listed URLs use the
	// current origin.
	episodes, err := c.GetAnimeEpisodes("https://animesfhd.net/serie/7")
	if err != nil || len(episodes) != 1 || episodes[0].URL != srv.URL+"/episod/9" {
		t.Fatalf("episodes=%+v err=%v", episodes, err)
	}
	if _, err := c.GetVersionsContext(t.Context(), "https://animesfhd.net/serie/7"); err != nil {
		t.Fatalf("versions: %v", err)
	}
	stream, err := c.GetEpisodeStreamURL("https://animesfhd.net/episod/9")
	if err != nil || stream != srv.URL+"/video.mp4" {
		t.Fatalf("stream=%q err=%v", stream, err)
	}

	for _, input := range []string{
		"http://animesfhd.net/serie/7",
		"https://user@animesfhd.net/serie/7",
		"https://animesfhd.net:8443/serie/7",
		"https://animesfhd.net.evil.example/serie/7",
		"https://animesfhd.net/episod/7",
	} {
		if _, err := c.GetAnimeEpisodes(input); err == nil {
			t.Errorf("accepted invalid title URL %q", input)
		}
	}
}
