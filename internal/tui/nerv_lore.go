package tui

import (
	"strings"
)

// What the series' audience knows by heart, worked into the layout: episode
// numbers as its title cards write them, SEELE's voice-only monoliths and a
// few of its lines. Short phrases only; no art, logo or lyrics of the show.
// Each Japanese string must be in fonts/glyphs.txt.

// The lines, each where it means something.
const (
	// congratulationsGloss closes the series: a finished download.
	congratulationsGloss = "おめでとう"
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
