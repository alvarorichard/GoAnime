package appflow

import (
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/api"
	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReopenResultsInSearchesOnlyWhenItMust(t *testing.T) {
	prevReopen, prevHome := reopenResultsFn, OpenSearchHomeFn
	t.Cleanup(func() { reopenResultsFn, OpenSearchHomeFn = prevReopen, prevHome })
	OpenSearchHomeFn = func(string) (tui.SearchHomeResult, error) { return tui.SearchHomeResult{Query: "edited"}, nil }

	for name, tc := range map[string]struct {
		err      error
		searched []string
	}{
		"results still there":   {nil, nil},
		"results gone":          {api.ErrNoSavedResults, []string{"bleach"}},
		"user edits the search": {api.ErrBackToSearch, []string{"edited"}},
	} {
		t.Run(name, func(t *testing.T) {
			var searched []string
			withSearchWithRetryFn(t, func(name, _ string) (*models.Anime, error) {
				searched = append(searched, name)
				return &models.Anime{Name: name}, nil
			})
			reopenResultsFn = func(name, _ string) (*models.Anime, error) {
				if tc.err != nil {
					return nil, tc.err
				}
				return &models.Anime{Name: name}, nil
			}
			anime, err := ReopenResultsIn("bleach", "")
			require.NoError(t, err)
			require.NotNil(t, anime)
			assert.Equal(t, tc.searched, searched)
		})
	}
}
