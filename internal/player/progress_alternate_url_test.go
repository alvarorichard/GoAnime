package player

import (
	"errors"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/tracking"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	currentEpisodeURL = "https://animesfhd.org/episod/9"
	legacyEpisodeURL  = "https://animesfhd.net/episod/9"
)

// Progress is keyed by episode URL, so a source that moved host has to find the
// rows saved under the previous one.
func TestFindProgressAfterHostChange(t *testing.T) {
	t.Parallel()
	saved := &tracking.Anime{EpisodeNumber: 5, PlaybackTime: 300}
	newer := &tracking.Anime{EpisodeNumber: 5, PlaybackTime: 900}
	started := &tracking.Anime{EpisodeNumber: 5}
	boom := errors.New("x")
	for _, tc := range []struct {
		name  string
		url   string
		store storeMock
		want  *tracking.Anime
		err   error
	}{
		{"saved under the old host", currentEpisodeURL, storeMock{rows: map[string]*tracking.Anime{legacyEpisodeURL + ":ep5": saved}}, saved, nil},
		{"old host and bare URL", currentEpisodeURL, storeMock{rows: map[string]*tracking.Anime{legacyEpisodeURL: saved}}, saved, nil},
		{"opened from an old link", legacyEpisodeURL, storeMock{rows: map[string]*tracking.Anime{currentEpisodeURL + ":ep5": saved}}, saved, nil},
		{"the episode's own row wins", currentEpisodeURL, storeMock{rows: map[string]*tracking.Anime{currentEpisodeURL + ":ep5": newer, legacyEpisodeURL + ":ep5": saved}}, newer, nil},
		// Starting an episode writes the bare URL without a position; that row
		// must not hide what the old host saved.
		{"started on the new host", currentEpisodeURL, storeMock{rows: map[string]*tracking.Anime{currentEpisodeURL: started, legacyEpisodeURL + ":ep5": saved}}, saved, nil},
		{"error on the old host", currentEpisodeURL, storeMock{errAt: map[string]error{legacyEpisodeURL + ":ep5": boom}}, nil, boom},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := findProgress(&tc.store, 1, tc.url, 5)
			require.ErrorIs(t, err, tc.err)
			assert.Same(t, tc.want, got)
		})
	}
}

func TestMatchEpisodeProgressAfterHostChange(t *testing.T) {
	t.Parallel()
	episodes := []models.Episode{
		{Number: "1", URL: "https://animesfhd.org/episod/1"},
		{Number: "2", URL: "https://animesfhd.org/episod/2"},
		{Number: "3", URL: "https://animesfhd.org/episod/3"},
	}
	saved := []tracking.Anime{
		{AllanimeID: "https://animesfhd.net/episod/1:ep1", EpisodeNumber: 1, PlaybackTime: 1400, Duration: 1440},
		{AllanimeID: "https://animesfhd.net/episod/2:ep2", EpisodeNumber: 2, PlaybackTime: 300, Duration: 1440},
		{AllanimeID: "https://animesfhd.org/episod/2:ep2", EpisodeNumber: 2, PlaybackTime: 700, Duration: 1440},
		{AllanimeID: "https://other.example/episod/3:ep3", EpisodeNumber: 3, PlaybackTime: 60, Duration: 1440},
	}

	got := matchEpisodeProgress(episodes, saved)

	require.Len(t, got, 2)
	assert.Equal(t, 1400, got[0].position)
	assert.Equal(t, 700, got[1].position, "progress saved under the current URL wins")
}
