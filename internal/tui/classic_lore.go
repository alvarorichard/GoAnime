package tui

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
)

const // runAwayGloss is Shinji's "I mustn't run away", while something loads.
runAwayGloss = "逃げちゃダメだ"

const // serviceGloss is Misato's sign-off to the next episode preview.
serviceGloss = "次回もサービスサービス"

// seelePlates are SEELE's council as it appears in the series: black monoliths
// with a number and "SOUND ONLY". As many as fit in width, at most five, one
// of them speaking.
func seelePlates(theme *Theme, width, frame int) []string {
	const plate = 9
	n := min((width+1)/(plate+1), 5)
	if n < 1 {
		return nil
	}
	speaking := -1
	if frame > 0 {
		speaking = (frame / 10) % n
	}
	var rows [5][]string
	for i := range n {
		border, text := theme.Faint, theme.Muted
		if i == speaking {
			border, text = theme.Alert, theme.Primary
		}
		side := border.Render("█")
		cell := func(s string) string {
			pad := plate - 2 - lipgloss.Width(s)
			return side + strings.Repeat(" ", pad/2) + text.Render(s) + strings.Repeat(" ", pad-pad/2) + side
		}
		for r, line := range []string{
			border.Render(strings.Repeat("▄", plate)),
			cell("SEELE"),
			cell(fmt.Sprintf("%02d", i+1)),
			cell("SOUND"),
			cell("ONLY"),
		} {
			rows[r] = append(rows[r], line)
		}
	}
	indent := strings.Repeat(" ", max((width-n*(plate+1)+1)/2, 0))
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, ansi.Truncate(indent+strings.Join(row, " "), width, ""))
	}
	return out
}
