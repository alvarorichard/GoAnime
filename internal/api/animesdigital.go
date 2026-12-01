package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/providers/animesdigital"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/util"
)

var (
	animesDigitalClientFn = animesdigital.Shared
	animesDigitalPickFn   = func(labels []string) (int, error) {
		return tui.PickLabels(labels, tui.PickOptions{
			Breadcrumb:   "AnimesDigital > Você quer assistir legendado ou dublado?",
			WindowTitle:  "GoAnime - AnimesDigital",
			ItemSingular: tui.UIText("option", "opção"),
			ItemPlural:   tui.UIText("options", "opções"),
		})
	}
)

const animesDigitalListBudget = 90 * time.Second

// GetAnimesDigitalEpisodes selects the title page for the desired audio and
// then lists all of its paginated episodes. Search pairs the two title pages;
// a title with only one audio never opens the picker.
func GetAnimesDigitalEpisodes(media *models.Anime) ([]models.Episode, error) {
	if media == nil || strings.TrimSpace(media.URL) == "" {
		return nil, fmt.Errorf("no AnimesDigital page for this title")
	}
	variants := animesdigital.ParseVariants(media.URL)
	target := variants.Subtitled
	if target == "" {
		target = variants.Dubbed
	}

	if variants.Subtitled != "" && variants.Dubbed != "" {
		useDubbed := false
		if pinned, ok := pinnedStartFlixAudio(); ok {
			useDubbed = strings.EqualFold(string(pinned), "Dublado")
		} else if idx, err := animesDigitalPickFn([]string{"Legendado", "Dublado"}); err == nil {
			useDubbed = idx == 1
		} else if errors.Is(err, tui.ErrPickBack) || errors.Is(err, tui.ErrPickCancelled) {
			// ESC is an answer: the user went back, not "subtitles, please".
			return nil, ErrBackToSearch
		} else {
			util.Debug("AnimesDigital: audio picker unavailable, taking subtitles", "err", err)
		}
		if useDubbed {
			target = variants.Dubbed
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), animesDigitalListBudget)
	defer cancel()
	return animesDigitalClientFn().GetAnimeEpisodesContext(ctx, target)
}
