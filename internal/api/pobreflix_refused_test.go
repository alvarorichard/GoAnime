package api

import (
	"errors"
	"fmt"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/scraper/providers/pobreflix"
	"github.com/stretchr/testify/assert"
)

func TestPobreflixFallbackErr(t *testing.T) {
	t.Parallel()
	refused := fmt.Errorf("%w: player page answered HTTP 403", pobreflix.ErrPlayerRefused)
	panel := errors.New("no server on the panel")

	assert.NoError(t, pobreflixFallbackErr(refused, nil), "a fallback that plays is not an error")
	assert.Equal(t, panel, pobreflixFallbackErr(errors.New("timeout"), panel))
	assert.Equal(t, ErrBackToSearch, pobreflixFallbackErr(refused, ErrBackToSearch))
	assert.Equal(t, ErrAudioUnavailable, pobreflixFallbackErr(refused, ErrAudioUnavailable))

	err := pobreflixFallbackErr(refused, panel)
	assert.ErrorIs(t, err, pobreflix.ErrPlayerRefused)
	assert.ErrorIs(t, err, panel)
	assert.Contains(t, err.Error(), "403")
}

func TestPobreflixPlayerHost(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "redeflixapi.click", pobreflixPlayerHost(" https://redeflixapi.click/filme/1 "))
	assert.Empty(t, pobreflixPlayerHost(""))
	assert.Empty(t, pobreflixPlayerHost("https://%zz"))
}
