package scraper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/netx"
	"github.com/stretchr/testify/assert"
)

func TestVerifyMedia(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/video.mp4":
			_, _ = w.Write([]byte("\x00\x00\x00 ftypisom"))
		case "/master.m3u8":
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\nlow/index.m3u8\n"))
		case "/low/index.m3u8":
			_, _ = w.Write([]byte("#EXTM3U\n#EXTINF:10,\nseg.webp\n"))
		case "/low/seg.webp":
			if r.Header.Get("Referer") != "https://player.test/" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte("segment"))
		case "/page":
			_, _ = w.Write([]byte("<!DOCTYPE html><title>gone</title>"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	for name, tc := range map[string]struct {
		path, referer string
		ok            bool
	}{
		"mp4":                  {"/video.mp4", "", true},
		"segment behind lists": {"/master.m3u8", "https://player.test/", true},
		"segment refused":      {"/master.m3u8", "", false},
		"web page":             {"/page", "", false},
		"missing":              {"/nothing", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := verifyMedia(t.Context(), probeMedia{URL: srv.URL + tc.path, Referer: tc.referer})
			assert.Equal(t, tc.ok, err == nil, "err = %v", err)
		})
	}
}

func TestCheckPlaybackClassifies(t *testing.T) {
	t.Parallel()
	parser := netx.NewParserError("HiAnime", "test", "markup changed", nil)
	blocked := netx.NewBlockedChallengeError("HiAnime", "test", "challenge", nil)
	type outcome struct {
		listed bool
		err    error
	}
	for name, tc := range map[string]struct {
		titles []outcome
		want   SourceHealthStatus
	}{
		"plays":                          {[]outcome{{true, nil}}, SourceHealthHealthy},
		"a later title plays":            {[]outcome{{true, parser}, {true, nil}}, SourceHealthHealthy},
		"a listing is broken":            {[]outcome{{false, parser}, {true, nil}}, SourceHealthFailed},
		"nothing plays":                  {[]outcome{{true, parser}, {true, parser}}, SourceHealthFailed},
		"only offline":                   {[]outcome{{true, netx.ErrMediaOffline}}, SourceHealthFailed},
		"blocked":                        {[]outcome{{true, blocked}}, SourceHealthSkipped},
		"broken is not hidden by blocks": {[]outcome{{true, parser}, {true, blocked}}, SourceHealthFailed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var results []*models.Anime
			for i := range tc.titles {
				results = append(results, &models.Anime{Name: "title", URL: string(rune('a' + i))})
			}
			sc := &MockScraper{searchFunc: func(string) ([]*models.Anime, error) { return results, nil }}
			play := func(_ context.Context, a *models.Anime) (probeMedia, bool, error) {
				o := tc.titles[a.URL[0]-'a']
				return probeMedia{}, o.listed, o.err
			}
			got := checkPlaybackWith(t.Context(), HiAnimeType, sc, play, func(context.Context, probeMedia) error { return nil })
			assert.Equal(t, tc.want, got.Status, got.Description)
		})
	}
}

func TestExactTitlesFirst(t *testing.T) {
	t.Parallel()
	got := exactTitlesFirst([]*models.Anime{{Name: "One Piece Film"}, {Name: "One Piece"}}, "one piece")
	assert.Equal(t, "One Piece", got[0].Name)
}
