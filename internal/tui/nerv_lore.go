package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// What the series' audience knows by heart, worked into the layout: episode
// numbers as its title cards write them, SEELE's voice-only monoliths and a
// few of its lines. Short phrases only; no art, logo or lyrics of the show.
// Each Japanese string must be in fonts/glyphs.txt.

// The lines, each where it means something.
const (
	// runAwayGloss is Shinji's "I mustn't run away", while something loads.
	runAwayGloss = "逃げちゃダメだ"
	// congratulationsGloss closes the series: a finished download.
	congratulationsGloss = "おめでとう"
	// serviceGloss is Misato's sign-off to the next episode preview.
	serviceGloss = "次回もサービスサービス"
)

// episodeDigits are the numerals of the title cards. They are the everyday
// ones: the formal 壱 and 弐 exist only in Japanese fonts, and a terminal that
// falls back to a Chinese one would draw boxes.
var episodeDigits = []string{"", "一", "二", "三", "四", "五", "六", "七", "八", "九"}

// episodeCard is an episode number as a title card writes it, such as 第十九話.
// It is "" outside 1 to 999, which the numerals here do not cover.
func episodeCard(n int) string {
	if n < 1 || n > 999 {
		return ""
	}
	var b strings.Builder
	b.WriteString("第")
	if hundreds := n / 100; hundreds > 0 {
		if hundreds > 1 {
			b.WriteString(episodeDigits[hundreds])
		}
		b.WriteString("百")
	}
	if tens := n / 10 % 10; tens > 0 {
		if tens > 1 {
			b.WriteString(episodeDigits[tens])
		}
		b.WriteString("十")
	}
	b.WriteString(episodeDigits[n%10])
	b.WriteString("話")
	return b.String()
}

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
