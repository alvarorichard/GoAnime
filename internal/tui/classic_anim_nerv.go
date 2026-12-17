package tui

import (
	"github.com/charmbracelet/x/ansi"
	"strings"
)

// bootText is what the sequence says at a frame, one entry per line; a line
// not yet due is empty, so the block never moves.
func classicBootText(theme *Theme, frame int) []string {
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
func classicBootScreen(theme *Theme, frame, width, height int) []string {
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

	stripes := classicNervLabelRule(theme, width, "NERV  //  A.T. FIELD", frame)
	out := []string{stripes, ""}
	text := classicBootText(theme, frame)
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
