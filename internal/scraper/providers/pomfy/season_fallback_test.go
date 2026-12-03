package pomfy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// When the partner season API does not answer, the season is numbered from the
// serie page; when the page cannot tell either, the API's error stays.
func TestSeasonFallsBackToTheSeriePage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/__data.json") {
			_, _ = w.Write(showPayloadJSON())
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)
	c := NewClientForTest(srv.Client(), srv.URL)

	season, err := c.Season(t.Context(), 1396, 2)
	require.NoError(t, err)
	assert.Equal(t, 2, season.Season)
	assert.Len(t, season.Episodes, 13)
	assert.Len(t, season.EpisodeNums, 13)
	assert.Len(t, season.AvailableNums, 13)
	assert.Equal(t, 1, season.Episodes[0].Number)
	assert.Equal(t, 13, season.Episodes[12].Number)

	_, err = c.Season(t.Context(), 1396, 9)
	require.Error(t, err, "a season the page does not list must keep the API's error")
	assert.Contains(t, err.Error(), "502")
}
