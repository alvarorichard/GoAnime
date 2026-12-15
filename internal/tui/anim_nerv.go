package tui

import (
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// What moves in the NERV layout. Every function draws the still picture at
// frame zero, and the same characters at every frame unless it says so: only
// the colors travel, so nothing on screen shifts under the reader.

// hazardRun draws n warning stripes, in bands two cells wide that travel right
// (dir 1) or left (dir -1).
func hazardRun(bright, dim *lipgloss.Style, n, frame, dir int) string {
	stripe := drawGlyph("╱", "/")
	if frame == 0 {
		return bright.Render(strings.Repeat(stripe, max(n, 0)))
	}
	var b strings.Builder
	for i := 0; i < n; {
		lit := hazardLit(i, frame, dir)
		j := i + 1
		for j < n && hazardLit(j, frame, dir) == lit {
			j++
		}
		style := dim
		if lit {
			style = bright
		}
		b.WriteString(style.Render(strings.Repeat(stripe, j-i)))
		i = j
	}
	return b.String()
}

func hazardLit(i, frame, dir int) bool { return ((i-dir*frame)%4+4)%4 < 2 }

// nervBar is a progress bar with a glint running along its filled part.
func nervBar(theme *Theme, width int, ratio float64, frame int) string {
	bar := renderBar(width, ratio, &theme.PanelBar, &theme.PanelTrack)
	filled := int(ratio*float64(width) + 0.5)
	if frame == 0 || filled < 2 {
		return bar
	}
	filled = min(filled, width)
	at := frame % (filled + 8) // a short rest between passes
	if at >= filled {
		return bar
	}
	fill, _ := meterRunes()
	return ansi.Truncate(bar, at, "") + theme.PanelValue.Render(string(fill)) + ansi.TruncateLeft(bar, at+1, "")
}

// nervScan is a placeholder row for a source still asking, with a scan line
// sweeping across it. row staggers the sweeps.
func nervScan(theme *Theme, char string, width, row, frame int) string {
	if frame == 0 {
		return theme.Faint.Render(strings.Repeat(char, width))
	}
	const beam = 4
	at := (frame*2+row*7)%(width+beam) - beam
	from, to := max(at, 0), min(max(at+beam, 0), width)
	return theme.Faint.Render(strings.Repeat(char, from)) +
		theme.Primary.Render(strings.Repeat(char, max(to-from, 0))) +
		theme.Faint.Render(strings.Repeat(char, width-max(to, from)))
}

// The boot sequence: the A.T. field opens ring by ring while the three MAGI
// come on line. It plays once, over the home screen, and any key ends it.
const (
	bootFrames    = 18
	bootMinWidth  = 40
	bootMinHeight = 14

	bootGloss = "起動"
)

// octagon puts the A.T. field's ring of radius r on the canvas, twice as wide
// as tall since cells are.
func octagon(canvas [][]rune, r int) {
	if r < 2 || len(canvas) == 0 {
		return
	}
	cy, cx := len(canvas)/2, len(canvas[0])/2
	put := func(y, x int, ch rune) {
		if y >= 0 && y < len(canvas) && x >= 0 && x < len(canvas[y]) {
			canvas[y][x] = ch
		}
	}
	slash, _ := utf8.DecodeRuneInString(drawGlyph("╱", "/"))
	back, _ := utf8.DecodeRuneInString(drawGlyph("╲", "\\"))
	corner := max(r/2, 1)
	for dy := -r; dy <= r; dy++ {
		over := max(abs(dy)-(r-corner), 0)
		x := 2*r - 2*over
		switch {
		case over == 0:
			put(cy+dy, cx-x, '│')
			put(cy+dy, cx+x, '│')
		case dy < 0:
			put(cy+dy, cx-x, slash)
			put(cy+dy, cx+x, back)
		default:
			put(cy+dy, cx-x, back)
			put(cy+dy, cx+x, slash)
		}
		if abs(dy) == r {
			for i := -x + 1; i < x; i++ {
				put(cy+dy, cx+i, '─')
			}
		}
	}
}

func abs(n int) int { return max(n, -n) }

// bootText is what the sequence says at a frame, one entry per line; a line
// not yet due is empty, so the block never moves.
func bootText(theme *Theme, frame int) []string {
	lines := make([]string, 8)
	if frame >= 2 {
		title := magiLabel
		if ShowJapanese() {
			title += " // " + bootGloss
		}
		lines[0] = theme.Header.Render(title)
	}
	for i, name := range magiNames {
		if frame < 4+2*i {
			continue
		}
		mark, word := drawGlyph("■", "#"), uiText("AGREE", "APROVADO")
		if ShowJapanese() {
			word = magiApprovedGloss
		}
		// Padded to one width, so the three line up.
		pad := strings.Repeat(" ", len(magiNames[1])-len(name))
		lines[2+i] = theme.Primary.Render(mark+" "+name+pad) + theme.PanelLabel.Render("  "+word+" ")
	}
	if frame >= 11 {
		lines[6] = theme.Header.Render("GOANIME") + theme.Primary.Render(" // "+nervStation())
	}
	if frame >= 13 {
		lines[7] = theme.Muted.Render(uiText("SYNCHRONIZATION COMPLETE", "SINCRONIZAÇÃO COMPLETA"))
	}
	return lines
}

// bootScreen draws one frame of the sequence, height rows of width cells.
func bootScreen(theme *Theme, frame, width, height int) []string {
	canvas := make([][]rune, height-4)
	for i := range canvas {
		canvas[i] = []rune(strings.Repeat(" ", width))
	}
	reach := min(len(canvas)/2-1, (width-2)/4)
	// The three fronts settle into nested rings as the MAGI connect.
	for ring := range 3 {
		age := min(frame-ring*3, 6)
		if age > 0 {
			octagon(canvas, (reach-2*ring)*age/6)
		}
	}

	stripes := nervLabelRule(theme, width, "NERV  //  A.T. FIELD", frame)
	out := []string{stripes, ""}
	text := bootText(theme, frame)
	top := (len(canvas) - len(text)) / 2
	// The words get a clear window of one width, whatever frame it is, so no
	// stub of an inner ring shows between them.
	window := min(len(magiNames[1])+20, width)
	left := (width - window) / 2
	// A pulse crosses the honeycomb on both flanks, clear of the text
	// window and the field even when the terminal is resized.
	wing := max(min(left-1, width/2-reach*2-2), 0)
	slash, back := drawGlyph("╱", "/"), drawGlyph("╲", "\\")
	tiles := [2]string{slash + "    " + back + "────", back + "────" + slash + "    "}
	for y, row := range canvas {
		line := theme.Primary.Render(string(row[wing : width-wing]))
		if i := y - top; i >= 0 && i < len(text) {
			pad := max(window-ansi.StringWidth(text[i]), 0)
			line = theme.Primary.Render(string(row[wing:left])) +
				strings.Repeat(" ", pad/2) + text[i] + strings.Repeat(" ", pad-pad/2) +
				theme.Primary.Render(string(row[left+window:width-wing]))
		}
		if wing >= 10 {
			pattern := []rune(strings.Repeat(tiles[y%2], wing/10+1))
			ink := theme.Faint
			if abs(y-len(canvas)/2) == (frame-1)%(len(canvas)/2+1) {
				ink = theme.PanelLabel.UnsetBackground()
			}
			side := ink.Render(string(pattern[:wing]))
			line = side + line + side
		} else if wing > 0 {
			pad := strings.Repeat(" ", wing)
			line = pad + line + pad
		}
		out = append(out, line)
	}
	skip := uiText("any key skips", "qualquer tecla pula")
	out = append(out, strings.Repeat(" ", max((width-ansi.StringWidth(skip))/2, 0))+theme.Faint.Render(skip),
		hazardRun(&theme.Primary, &theme.Border, width, frame, -1))
	return out
}
