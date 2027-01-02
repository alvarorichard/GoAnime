package providers

import (
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/api/source"
	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/scraper"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/providers/animedrive"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEpisodeNumber(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   *models.Episode
		want string
	}{
		{"nil episode", nil, ""},
		{"empty episode", &models.Episode{}, ""},
		{"Number string set", &models.Episode{Number: "12"}, "12"},
		{"Num int set", &models.Episode{Num: 7}, "7"},
		{"Number wins over Num", &models.Episode{Number: "abc", Num: 5}, "abc"},
		{"Num zero falls through", &models.Episode{Num: 0}, ""},
		{"Num negative ignored", &models.Episode{Num: -1}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := EpisodeNumber(tt.in)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestAllAnimeProvider_KindAndHasSeasons(t *testing.T) {
	t.Parallel()
	p := &hianimeProvider{}
	assert.Equal(t, source.HiAnime, p.Describe().Kind)
	assert.False(t, p.HasSeasons())
}

func TestAnimeFireProvider_KindAndHasSeasons(t *testing.T) {
	t.Parallel()
	p := &animeFireProvider{}
	assert.Equal(t, source.AnimeFire, p.Describe().Kind)
	assert.False(t, p.HasSeasons())
}

func TestGoyabuProvider_KindAndHasSeasons(t *testing.T) {
	t.Parallel()
	p := &goyabuProvider{}
	assert.Equal(t, source.Goyabu, p.Describe().Kind)
	assert.False(t, p.HasSeasons())
}

func TestAnimesDigitalProvider_KindAndHasSeasons(t *testing.T) {
	t.Parallel()
	p := &animesDigitalProvider{}
	assert.Equal(t, source.AnimesDigital, p.Describe().Kind)
	assert.False(t, p.HasSeasons())
}

func TestAnrollProvider_KindAndHasSeasons(t *testing.T) {
	t.Parallel()
	p := &anrollProvider{}
	assert.Equal(t, source.Anroll, p.Describe().Kind)
	assert.False(t, p.HasSeasons())
}

func TestStartFlixProvider_KindAndHasSeasons(t *testing.T) {
	t.Parallel()
	p := &startFlixProvider{}
	assert.Equal(t, source.StartFlix, p.Describe().Kind)
	assert.True(t, p.HasSeasons())
}

func TestTopCineProvider_KindAndHasSeasons(t *testing.T) {
	t.Parallel()
	p := &topCineProvider{}
	assert.Equal(t, source.TopCine, p.Describe().Kind)
	assert.True(t, p.HasSeasons())
}

func TestAnimeFireProvider_Describe(t *testing.T) {
	t.Parallel()
	d := (&animeFireProvider{}).Describe()
	assert.Equal(t, source.AnimeFire, d.Kind)
	assert.Equal(t, 10, d.Priority)
	assert.Equal(t, []string{"Animefire.io", "AnimeFire"}, d.Explicit)
	assert.Equal(t, []string{"[animefire]"}, d.Tags)
	assert.Equal(t, []string{"animefire"}, d.URLMatchers)
}

func TestGoyabuProvider_Describe(t *testing.T) {
	t.Parallel()
	d := (&goyabuProvider{}).Describe()
	assert.Equal(t, source.Goyabu, d.Kind)
	assert.Equal(t, 20, d.Priority)
	assert.Equal(t, []string{"Goyabu"}, d.Explicit)
	assert.Equal(t, []string{"[goyabu]"}, d.Tags)
	assert.Equal(t, []string{"goyabu"}, d.URLMatchers)
}

func TestAnimesDigitalProvider_Describe(t *testing.T) {
	t.Parallel()
	d := (&animesDigitalProvider{}).Describe()
	assert.Equal(t, source.AnimesDigital, d.Kind)
	assert.Equal(t, 30, d.Priority)
	assert.Equal(t, []string{"AnimesDigital"}, d.Explicit)
	assert.Equal(t, []string{"[animesdigital]"}, d.Tags)
	assert.Equal(t, []string{"animesdigital.org"}, d.URLMatchers)
	assert.Equal(t, "https://animesdigital.org", d.ProbeURL)
	assert.False(t, d.DefaultDisabled)
}

func TestAnrollProvider_Describe(t *testing.T) {
	t.Parallel()
	d := (&anrollProvider{}).Describe()
	assert.Equal(t, source.Anroll, d.Kind)
	assert.Equal(t, 35, d.Priority)
	assert.Equal(t, []string{"AnimesROLL"}, d.Explicit)
	assert.Equal(t, []string{"[animesroll]"}, d.Tags)
	assert.Equal(t, []string{"anroll.io"}, d.URLMatchers)
	assert.Equal(t, "https://anroll.io", d.ProbeURL)
	assert.False(t, d.DefaultDisabled)
}

func TestStartFlixProvider_Describe(t *testing.T) {
	t.Parallel()
	d := (&startFlixProvider{}).Describe()
	assert.Equal(t, source.StartFlix, d.Kind)
	assert.Equal(t, 40, d.Priority)
	assert.Equal(t, []string{"StartFlix"}, d.Explicit)
	assert.Equal(t, []string{"[startflix]"}, d.Tags)
	assert.Equal(t, []string{"startflix", "painel-aso"}, d.URLMatchers)
	assert.False(t, d.DefaultDisabled, "StartFlix is the movie/TV source and must search by default")
}

func TestTopCineProvider_Describe(t *testing.T) {
	t.Parallel()
	d := (&topCineProvider{}).Describe()
	assert.Equal(t, source.TopCine, d.Kind)
	assert.Equal(t, 45, d.Priority)
	assert.Equal(t, []string{"TopCine"}, d.Explicit)
	assert.Equal(t, []string{"[topcine]"}, d.Tags)
	assert.Equal(t, []string{"topcine"}, d.URLMatchers)
	assert.Equal(t, "https://topcine3.site", d.ProbeURL)
	assert.False(t, d.DefaultDisabled, "TopCine is offered next to StartFlix and must search by default")
	assert.Equal(t, sourceDisplayName(source.TopCine), d.Explicit[0], "a saved title must route back by its display name")
}

// Each provider's scraper() builds a standalone, correctly-typed adapter on the
// Model B path (nil sm) — no ScraperManager involved.
func TestAllAnimeProvider_Scraper(t *testing.T) {
	t.Parallel()
	ad, err := (&hianimeProvider{}).scraper()
	require.NoError(t, err)
	require.NotNil(t, ad)
	assert.Equal(t, scraper.HiAnimeType, ad.GetType())
}

func TestAnimeFireProvider_Scraper(t *testing.T) {
	t.Parallel()
	ad, err := (&animeFireProvider{}).scraper()
	require.NoError(t, err)
	require.NotNil(t, ad)
	assert.Equal(t, scraper.AnimefireType, ad.GetType())
}

func TestGoyabuProvider_Scraper(t *testing.T) {
	t.Parallel()
	ad, err := (&goyabuProvider{}).scraper()
	require.NoError(t, err)
	require.NotNil(t, ad)
	assert.Equal(t, scraper.GoyabuType, ad.GetType())
}

func TestAnimesDigitalProvider_Scraper(t *testing.T) {
	t.Parallel()
	ad, err := (&animesDigitalProvider{}).scraper()
	require.NoError(t, err)
	require.NotNil(t, ad)
	assert.Equal(t, scraper.AnimesDigitalType, ad.GetType())
	_, contextual := ad.(scraper.ContextualScraper)
	assert.True(t, contextual)
}

func TestAnrollProvider_Scraper(t *testing.T) {
	t.Parallel()
	ad, err := (&anrollProvider{}).scraper()
	require.NoError(t, err)
	require.NotNil(t, ad)
	assert.Equal(t, scraper.AnrollType, ad.GetType())
	_, contextual := ad.(scraper.ContextualScraper)
	assert.True(t, contextual)
}

func TestStartFlixProvider_Scraper(t *testing.T) {
	t.Parallel()
	ad, err := (&startFlixProvider{}).scraper()
	require.NoError(t, err)
	require.NotNil(t, ad)
	assert.Equal(t, scraper.StartFlixType, ad.GetType())
	_, contextual := ad.(scraper.ContextualScraper)
	assert.True(t, contextual, "StartFlix searches must be cancellable by the fan-out deadline")
}

func TestTopCineProvider_Scraper(t *testing.T) {
	t.Parallel()
	ad, err := (&topCineProvider{}).scraper()
	require.NoError(t, err)
	require.NotNil(t, ad)
	assert.Equal(t, scraper.TopCineType, ad.GetType())
	_, contextual := ad.(scraper.ContextualScraper)
	assert.True(t, contextual, "TopCine searches must be cancellable by the fan-out deadline")
}

// TestSourceRegistry_LiveSourcesRegistered verifies init() populated the
// Model B registry with every live source.
func TestSourceRegistry_LiveSourcesRegistered(t *testing.T) {
	t.Parallel()
	for _, kind := range []source.SourceKind{source.HiAnime, source.AnimeFire, source.Goyabu, source.AnimesDigital, source.Anroll, source.AnimesFHD, source.StartFlix, source.TopCine, source.AnimeDrive} {
		s, ok := source.Registered(kind)
		require.True(t, ok, "source %s must be registered", kind)
		assert.Equal(t, kind, s.Describe().Kind)
	}
}

func TestAnimeDriveProvider_EnabledByDefaultAndPriority(t *testing.T) {
	t.Parallel()
	s, ok := source.Registered(source.AnimeDrive)
	require.True(t, ok)
	descriptor := s.Describe()
	assert.Equal(t, 60, descriptor.Priority)
	assert.False(t, descriptor.DefaultDisabled, "AnimeDrive playback is verified live; it ships enabled")
}

// TestResolve_LiveRegistry resolves against the REAL registry populated by
// this package's init() — it pins the production descriptors' matching
// behavior end to end (the source-package tests use mirrored fakes).
func TestResolve_LiveRegistry(t *testing.T) {
	t.Setenv("GOANIME_ENABLED_SOURCES", "AnimeDrive")
	t.Setenv("GOANIME_DISABLED_SOURCES", "")
	tests := []struct {
		name     string
		anime    *models.Anime
		wantKind source.SourceKind
	}{
		{"nil anime", nil, source.Unknown},
		{"empty anime", &models.Anime{}, source.Unknown},
		{"explicit AnimeFire legacy", &models.Anime{Source: "Animefire.io"}, source.AnimeFire},
		{"explicit Goyabu", &models.Anime{Source: "Goyabu"}, source.Goyabu},
		{"explicit AnimesDigital", &models.Anime{Source: "AnimesDigital"}, source.AnimesDigital},
		{"animesdigital URL", &models.Anime{URL: "https://animesdigital.org/anime/a/one-piece"}, source.AnimesDigital},
		{"explicit AnimesROLL", &models.Anime{Source: "AnimesROLL"}, source.Anroll},
		{"explicit AnimesFHD", &models.Anime{Source: "AnimesFHD"}, source.AnimesFHD},
		{"AnimesFHD URL", &models.Anime{URL: "https://animesfhd.net/serie/1"}, source.AnimesFHD},
		{"AnimesFHD .org URL", &models.Anime{URL: "https://animesfhd.org/serie/1"}, source.AnimesFHD},
		{"anroll URL", &models.Anime{URL: "https://anroll.io/anime/one-piece/"}, source.Anroll},
		// SuperFlix was removed; a title saved under it no longer routes.
		{"removed SuperFlix", &models.Anime{Source: "SuperFlix"}, source.Unknown},
		{"explicit StartFlix", &models.Anime{Source: "StartFlix"}, source.StartFlix},
		{"explicit TopCine", &models.Anime{Source: "TopCine"}, source.TopCine},
		// A TopCine episode plays from the StartFlix panel; the title's Source
		// still routes it back to TopCine.
		{"TopCine title, panel URL", &models.Anime{Source: "TopCine", URL: "https://www.painel-aso.sbs/embed/1396"}, source.TopCine},
		{"explicit AnimeDrive", &models.Anime{Source: "AnimeDrive"}, source.AnimeDrive},
		{"explicit wins over URL", &models.Anime{Source: "Goyabu", URL: "https://animefire.plus/x"}, source.Goyabu},
		{"english tag", &models.Anime{Name: "Naruto [English]"}, source.HiAnime},
		{"animefire tag", &models.Anime{Name: "Naruto [AnimeFire]"}, source.AnimeFire},
		{"animedrive tag", &models.Anime{Name: "Naruto [animedrive]"}, source.AnimeDrive},
		{"AnimeDrive URL uses registered host", &models.Anime{URL: animedrive.AnimeDriveBase + "/anime/x"}, source.AnimeDrive},
		{"goyabu URL", &models.Anime{URL: "https://goyabu.to/naruto"}, source.Goyabu},
		{"startflix URL", &models.Anime{URL: "https://www.startflix.biz/series/naruto/"}, source.StartFlix},
		{"startflix panel URL", &models.Anime{URL: "https://www.painel-aso.sbs/filme/tt0816692"}, source.StartFlix},
		{"PT-BR fallback", &models.Anime{Name: "Naruto [PT-BR]"}, source.AnimeFire},
		{"unknown", &models.Anime{Name: "X", URL: "https://example.com/v"}, source.Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, resolved := source.Resolve(tt.anime)
			assert.Equal(t, tt.wantKind, resolved.Kind, "reason: %s", resolved.Reason)
			if tt.wantKind != source.Unknown {
				require.NotNil(t, src)
				assert.Equal(t, tt.wantKind, src.Describe().Kind)
			}
		})
	}
}

// TestResolveURL_LiveRegistry mirrors TestResolve_LiveRegistry for URL-only
// resolution against the real registered descriptors.
func TestResolveURL_LiveRegistry(t *testing.T) {
	t.Setenv("GOANIME_ENABLED_SOURCES", "AnimeDrive")
	t.Setenv("GOANIME_DISABLED_SOURCES", "")
	tests := []struct {
		url      string
		wantKind source.SourceKind
	}{
		{"", source.Unknown},
		{"https://animefire.plus/ep/naruto-1", source.AnimeFire},
		{"https://goyabu.to/ep/naruto-1", source.Goyabu},
		{"https://animesdigital.org/video/a/139026/", source.AnimesDigital},
		{"https://anroll.io/68023/", source.Anroll},
		{"https://animesfhd.net/episod/22882", source.AnimesFHD},
		{"https://animesfhd.org/episod/22882", source.AnimesFHD},
		// The AllAnime host was removed; its URLs now resolve to nothing.
		{"https://allanime.to/anime/hHjXnUTda", source.Unknown},
		// Previous SuperFlix host was removed too.
		{"https://superflix.to/naruto", source.Unknown},
		{"https://www.startflix.biz/series/naruto/", source.StartFlix},
		{"https://topcine3.site/filme/zona-zero", source.TopCine},
		{animedrive.AnimeDriveBase + "/anime/naruto", source.AnimeDrive},
		{"https://example.com/video", source.Unknown},
	}
	for _, tt := range tests {
		t.Run("url="+tt.url, func(t *testing.T) {
			_, resolved := source.ResolveURL(tt.url)
			assert.Equal(t, tt.wantKind, resolved.Kind, "reason: %s", resolved.Reason)
		})
	}
}
