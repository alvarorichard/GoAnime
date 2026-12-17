package playback

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/discord"
	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/player"
	"github.com/alvarorichard/Goanime/v2/internal/util/leakcheck"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNERVPlaybackCascade(t *testing.T) {
	baseline := leakcheck.Count(t)
	t.Cleanup(func() { leakcheck.AssertNoNewLeaks(t, baseline) })
	video, data, status := videoURLFor, episodeDataFor, episodeStatus
	t.Cleanup(func() { videoURLFor, episodeDataFor, episodeStatus = video, data, status })
	a := seriesAnime()
	a.Source = "StartFlix"
	eps := sampleEpisodes(2)
	var trace []string
	episodeStatus = func(label, detail string) bool {
		assert.Contains(t, label, "EP.02")
		assert.Contains(t, detail, "Loading episode")
		trace = append(trace, "notice")
		return true
	}
	videoURLFor = func(_ context.Context, ep *models.Episode, _ *models.Anime) (string, error) {
		trace = append(trace, "stream")
		assert.Equal(t, 2, ep.Num)
		return "chosen-url", nil
	}
	episodeDataFor = func(_ int, n int, a *models.Anime) error {
		a.Episodes = eps[:n]
		return nil
	}
	env := newFakeFlow().env
	env.downloadAndPlay = func(url string, _ []models.Episode, n int, _ string, label string, _, _ int, _ *discord.RichPresenceUpdater, name string, _ int, got *models.Anime) error {
		trace = append(trace, "player")
		assert.Equal(t, "chosen-url", url)
		assert.Equal(t, "Show", name)
		assert.Equal(t, 2, n)
		assert.Equal(t, "2", label)
		assert.Equal(t, eps, got.Episodes)
		return player.ErrUserQuit
	}
	var paused bool
	var mu sync.Mutex
	err := playEpisodeIn(context.Background(), env, a, eps, 2, eps[1].URL, "2", false, &paused, &mu)
	require.ErrorIs(t, err, player.ErrUserQuit)
	assert.Equal(t, []string{"notice", "stream", "player"}, trace)
}

func TestLibraryTVBackBeforePlayback(t *testing.T) {
	f := newFakeFlow()
	withSelector(t, func([]models.Episode) (string, string, error) { return "", "", player.ErrBackRequested }, nil)
	a := seriesAnime()
	a.MediaType = models.MediaTypeTV
	log, err := os.CreateTemp(t.TempDir(), "screen")
	require.NoError(t, err)
	prev := os.Stdout
	os.Stdout = log
	defer func() { os.Stdout = prev }()
	require.ErrorIs(t, runSeries(f.env, context.Background(), a, sampleEpisodes(2), 2, false), player.ErrBackToAnimeSelection)
	os.Stdout = prev
	require.NoError(t, log.Close())
	raw, err := os.ReadFile(log.Name())
	require.NoError(t, err)
	assert.Contains(t, string(raw), "The selected TV show has 2 episodes.")
	assert.Empty(t, f.episodePlays)
}
