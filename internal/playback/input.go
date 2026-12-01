package playback

import (
	"errors"

	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/util"
)

// menuItem maps a display label to the short code returned by GetUserInput,
// and to the key that picks it at once.
type menuItem struct {
	Label string
	Value string
	Key   string
}

// findMenuFunc is a package-level indirection over the fancy picker so tests
// can drive GetUserInput without opening a TTY.
var findMenuFunc = func(items []menuItem) (int, error) {
	pickItems := make([]tui.PickItem, len(items))
	for i, it := range items {
		pickItems[i] = tui.PickItem{Label: it.Label, Key: it.Key}
	}
	return tui.Pick(pickItems, tui.PickOptions{
		Breadcrumb:   "Playback > Next",
		WindowTitle:  "GoAnime - Menu",
		ItemSingular: tui.UIText("option", "opção"),
		ItemPlural:   tui.UIText("options", "opções"),
		Action:       tui.UIText("choose", "escolher"),
	})
}

// GetUserInput shows post-playback menu. Pass isMovie=true for movies to show
// a simplified menu without episode navigation options.
func GetUserInput(isMovie ...bool) string {
	movie := len(isMovie) > 0 && isMovie[0]

	var items []menuItem
	if movie {
		// Movie: no episode navigation
		items = []menuItem{
			{tui.UIText("Replay movie", "Rever filme"), "n", "r"},
			{tui.UIText("Change movie", "Escolher outro filme"), "c", "c"},
			{tui.UIText("← Back", "← Voltar"), "back", "esc"},
			{tui.UIText("Quit", "Sair"), "q", "q"},
		}
	} else {
		// TV series / anime: full episode navigation
		items = []menuItem{
			{tui.UIText("Next episode", "Próximo episódio"), "n", "n"},
			{tui.UIText("Previous episode", "Episódio anterior"), "p", "p"},
			{tui.UIText("Select episode", "Escolher episódio"), "e", "e"},
			{tui.UIText("Change anime", "Escolher outro anime"), "c", "c"},
			{tui.UIText("← Back", "← Voltar"), "back", "esc"},
			{tui.UIText("Quit", "Sair"), "q", "q"},
		}
	}

	idx, err := findMenuFunc(items)
	if err != nil {
		// Esc/back from the fancy picker is an intentional exit path.
		if errors.Is(err, tui.ErrPickBack) {
			return "back"
		}
		// A broken menu must not auto-advance: returning "n" here made
		// HandleSeries/HandleMovie auto-play forever on non-TTY terminals.
		util.Errorf("Error showing menu: %v", err)
		return "q"
	}
	if idx < 0 || idx >= len(items) {
		return "q"
	}
	return items[idx].Value
}
