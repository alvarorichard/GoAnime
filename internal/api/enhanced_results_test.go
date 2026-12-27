package api

import (
	"context"
	"errors"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/api/source"
	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSearchAnimeEnhancedCore_ResultScreenCascade(t *testing.T) {
	t.Parallel()

	t.Run("search sort select enrich", func(t *testing.T) {
		t.Parallel()
		english := &models.Anime{Name: "Frieren [English]", Source: "HiAnime", URL: "frieren"}
		portuguese := &models.Anime{Name: "Frieren [PT-BR]", URL: "https://animefire.example/frieren", Year: "2023"}
		providerResults := []*models.Anime{english, nil, portuguese}
		var selectedInput []*models.Anime
		var gotKinds []source.SourceKind
		search := func(_ context.Context, query string, kinds []source.SourceKind) ([]*models.Anime, error) {
			assert.Equal(t, "frieren", query)
			gotKinds = kinds
			return providerResults, nil
		}
		selectAnime := func(animes []*models.Anime) (*models.Anime, error) {
			selectedInput = animes
			return animes[0], nil
		}
		enrich := func(anime *models.Anime) error {
			anime.ImageURL = "mock://cover"
			return nil
		}

		selected, err := searchAnimeEnhanced("frieren", " animefire ", search, selectAnime, enrich)

		require.NoError(t, err)
		require.Len(t, selectedInput, 2)
		assert.Same(t, portuguese, selectedInput[0])
		assert.Equal(t, "Animefire.io", portuguese.Source)
		assert.Equal(t, []source.SourceKind{source.AnimeFire}, gotKinds)
		assert.Same(t, portuguese, selected)
		assert.Equal(t, "mock://cover", selected.ImageURL)
		assert.Equal(t, []*models.Anime{english, nil, portuguese}, providerResults, "sorting must not reorder provider-owned slices")
	})

	t.Run("source selector maps exact kinds", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			src  string
			want []source.SourceKind
		}{
			{src: "hianime", want: []source.SourceKind{source.HiAnime}},
			{src: "miruro", want: []source.SourceKind{source.Miruro}},
			{src: "english", want: []source.SourceKind{source.HiAnime, source.Miruro, source.PlutoTV}},
			{src: "AnimeFire", want: []source.SourceKind{source.AnimeFire}},
			{src: " goyabu ", want: []source.SourceKind{source.Goyabu}},
			{src: "animedrive", want: []source.SourceKind{source.AnimeDrive}},
			{src: "animesdigital", want: []source.SourceKind{source.AnimesDigital}},
			{src: "anroll", want: []source.SourceKind{source.Anroll}},
			{src: "animesfhd", want: []source.SourceKind{source.AnimesFHD}},
			{src: "superflix", want: nil}, // removed source: no longer a valid selector
			{src: "StartFlix", want: []source.SourceKind{source.StartFlix}},
			{src: "topcine", want: []source.SourceKind{source.TopCine}},
			{src: "pobreflix", want: []source.SourceKind{source.Pobreflix}},
			{src: "pomfy", want: []source.SourceKind{source.Pomfy}},
			{src: MovieTVSources, want: []source.SourceKind{source.StartFlix, source.TopCine, source.Pobreflix, source.Pomfy, source.PlutoTV}},
			{src: "ptbr", want: []source.SourceKind{source.AnimeFire, source.Goyabu, source.AnimesDigital, source.Anroll, source.AnimesFHD, source.StartFlix, source.TopCine, source.Pobreflix, source.Pomfy, source.AnimeDrive, source.PlutoTV}},
			{src: "pt-br", want: []source.SourceKind{source.AnimeFire, source.Goyabu, source.AnimesDigital, source.Anroll, source.AnimesFHD, source.StartFlix, source.TopCine, source.Pobreflix, source.Pomfy, source.AnimeDrive, source.PlutoTV}},
			{src: "unknown", want: nil},
			{src: "", want: nil},
		}
		for _, tt := range tests {
			t.Run(tt.src, func(t *testing.T) {
				anime := &models.Anime{Name: "Frieren", Source: "Existing"}
				var got []source.SourceKind
				search := func(_ context.Context, _ string, kinds []source.SourceKind) ([]*models.Anime, error) {
					got = kinds
					return []*models.Anime{anime}, nil
				}
				selected, err := searchAnimeEnhanced("frieren", tt.src, search, func([]*models.Anime) (*models.Anime, error) {
					return anime, nil
				}, nil)
				require.NoError(t, err)
				assert.Same(t, anime, selected)
				assert.Equal(t, tt.want, got)
			})
		}
	})

	t.Run("source fallback is strict and case insensitive", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			name string
			src  string
			url  string
			want string
		}{
			{name: "explicit hianime source", src: "hianime", url: "opaque", want: "HiAnime"},
			{name: "explicit goyabu source", src: "goyabu", url: "opaque", want: "Goyabu"},
			{name: "explicit animesdigital source", src: "animesdigital", url: "opaque", want: "AnimesDigital"},
			{name: "animesdigital URL", url: "https://animesdigital.org/anime/a/frieren", want: "AnimesDigital"},
			{name: "explicit anroll source", src: "anroll", url: "opaque", want: "AnimesROLL"},
			{name: "anroll URL", url: "https://anroll.io/anime/frieren/", want: "AnimesROLL"},
			{name: "explicit AnimesFHD", src: "animesfhd", url: "opaque", want: "AnimesFHD"},
			{name: "AnimesFHD URL", url: "https://animesfhd.net/serie/1", want: "AnimesFHD"},
			{name: "AnimesFHD .org URL", url: "https://animesfhd.org/serie/1", want: "AnimesFHD"},
			{name: "explicit startflix source", src: "startflix", url: "https://www.startflix.biz/series/x/", want: "StartFlix"},
			{name: "removed superflix selector sets nothing", src: "superflix", url: "8143", want: ""},
			{name: "hianime URL", url: "https://HIANIME.at/frieren-1", want: "HiAnime"},
			// The removed anidb.app host must not be mistaken for HiAnime.
			{name: "legacy anidb URL", url: "https://ANIDB.app/anime/frieren-1", want: ""},
			{name: "animefire URL", url: "HTTPS://ANIMEFIRE.PLUS/frieren", want: "Animefire.io"},
			{name: "goyabu URL", url: "https://GOYABU.example/frieren", want: "Goyabu"},
			{name: "AnimeDrive URL", url: "https://animesdrive.cloud/anime/frieren", want: "AnimeDrive"},
			{name: "startflix URL", url: "https://WWW.STARTFLIX.biz/filmes/x/", want: "StartFlix"},
			{name: "sflix URL matches nothing", url: "https://SFLIX.example/tv/1", want: ""},
			{name: "bare numeric matches nothing", url: "8143", want: ""},
			{name: "bare punctuation matches nothing", url: "abc/def", want: ""},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				anime := &models.Anime{Name: "Frieren", URL: tt.url}
				selected, err := searchAnimeEnhanced("frieren", tt.src, func(context.Context, string, []source.SourceKind) ([]*models.Anime, error) {
					return []*models.Anime{anime}, nil
				}, func([]*models.Anime) (*models.Anime, error) { return anime, nil }, nil)
				require.NoError(t, err)
				assert.Same(t, anime, selected)
				assert.Equal(t, tt.want, anime.Source)
			})
		}
	})

	t.Run("selection failures short circuit enrichment", func(t *testing.T) {
		t.Parallel()
		anime := &models.Anime{Name: "Frieren", Source: "AnimeFire"}
		search := func(context.Context, string, []source.SourceKind) ([]*models.Anime, error) {
			return []*models.Anime{anime}, nil
		}
		for _, tt := range []struct {
			name      string
			selection *models.Anime
			err       error
			want      error
			contains  string
		}{
			{name: "back", err: tui.ErrSelectionBack, want: ErrBackToSearch},
			{name: "cancel", err: tui.ErrSelectionCancelled, want: ErrSearchAborted},
			{name: "cancel keeps the TUI cause", err: tui.ErrSelectionCancelled, want: tui.ErrSelectionCancelled},
			{name: "arbitrary", err: context.Canceled, want: context.Canceled},
			{name: "nil without error", contains: "selection returned nil"},
		} {
			t.Run(tt.name, func(t *testing.T) {
				enrichCalled := false
				selected, err := searchAnimeEnhanced("frieren", "", search, func([]*models.Anime) (*models.Anime, error) {
					return tt.selection, tt.err
				}, func(*models.Anime) error {
					enrichCalled = true
					return nil
				})
				assert.Nil(t, selected)
				require.Error(t, err)
				if tt.want != nil {
					assert.ErrorIs(t, err, tt.want)
				}
				if tt.contains != "" {
					assert.Contains(t, err.Error(), tt.contains)
				}
				assert.False(t, enrichCalled)
			})
		}
	})

	t.Run("missing selector is controlled", func(t *testing.T) {
		t.Parallel()
		anime := &models.Anime{Name: "Frieren", Source: "AnimeFire"}
		selected, err := searchAnimeEnhanced("frieren", "", func(context.Context, string, []source.SourceKind) ([]*models.Anime, error) {
			return []*models.Anime{anime}, nil
		}, nil, nil)
		assert.Nil(t, selected)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "selection not configured")
	})

	t.Run("search failures short circuit selection", func(t *testing.T) {
		t.Parallel()
		for _, tt := range []struct {
			name   string
			search SearchFetchFunc
			want   error
		}{
			{name: "missing dependency", search: nil},
			{name: "context cancelled", search: func(context.Context, string, []source.SourceKind) ([]*models.Anime, error) {
				return nil, context.Canceled
			}, want: context.Canceled},
			{name: "nil results", search: func(context.Context, string, []source.SourceKind) ([]*models.Anime, error) { return nil, nil }},
			{name: "only nil entries", search: func(context.Context, string, []source.SourceKind) ([]*models.Anime, error) {
				return []*models.Anime{nil, nil}, nil
			}},
		} {
			t.Run(tt.name, func(t *testing.T) {
				selectCalled := false
				selected, err := searchAnimeEnhanced("frieren", "", tt.search, func([]*models.Anime) (*models.Anime, error) {
					selectCalled = true
					return nil, nil
				}, nil)
				assert.Nil(t, selected)
				require.Error(t, err)
				if tt.want != nil {
					assert.ErrorIs(t, err, tt.want)
				}
				assert.False(t, selectCalled)
			})
		}
	})

	t.Run("enrichment is optional and best effort", func(t *testing.T) {
		t.Parallel()
		for _, enrich := range []func(*models.Anime) error{
			nil,
			func(*models.Anime) error { return errors.New("metadata offline") },
		} {
			anime := &models.Anime{Name: "Frieren", Source: "AnimeFire"}
			selected, err := searchAnimeEnhanced("frieren", "", func(context.Context, string, []source.SourceKind) ([]*models.Anime, error) {
				return []*models.Anime{anime}, nil
			}, func([]*models.Anime) (*models.Anime, error) { return anime, nil }, enrich)
			require.NoError(t, err)
			assert.Same(t, anime, selected)
		}
	})
}
