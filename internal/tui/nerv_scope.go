package tui

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// nervScope traces two harmonics on the same half-cell grid. Their phase
// difference closes and opens over eight beats. A single bright trace means
// the signals coincide. Frame zero is the still illustration.
func nervScope(t *Theme, width, rows, frame int) []string {
	if rows < 3 {
		return nervWave(&t.Meter, width, rows, frame)
	}
	offset := 1.6 + 1.4*math.Sin(float64(frame)*math.Pi/16)
	phase := float64(frame) * 0.27
	traces := make([][2]int, width)
	for x := range traces {
		angle := float64(x)*0.24 - phase
		for i, v := range []float64{angle, angle + offset} {
			signal := .76*math.Sin(v) + .22*math.Sin(2*v+phase*.5)
			traces[x][i] = int((1 + signal) * float64(rows))
		}
	}

	// Group adjacent cells by ink to keep terminal updates small.
	grid, a, b, both, beam := t.Faint, t.Meter, t.PanelLabel.UnsetBackground(), t.Text.Bold(true), t.Border
	styles := [...]lipgloss.Style{grid, a, b, both, beam}
	out := make([]string, rows)
	for y := range rows {
		var line, run strings.Builder
		ink := 0
		flush := func() {
			if run.Len() > 0 {
				line.WriteString(styles[ink].Render(run.String()))
				run.Reset()
			}
		}
		for x, pair := range traces {
			next, mark := 0, ' '
			switch {
			case frame > 0 && x == (frame*2)%width:
				next, mark = 4, '│'
			case x%8 == 0:
				mark = '·'
			case y == rows/2:
				mark = '─'
			}
			for i, h := range pair {
				if h/2 != y {
					continue
				}
				if next == 1 {
					next, mark = 3, '█'
				} else {
					next, mark = i+1, '▀'
					if h%2 == 1 {
						mark = '▄'
					}
				}
			}
			if next != ink {
				flush()
				ink = next
			}
			run.WriteRune(mark)
		}
		flush()
		out[y] = line.String()
	}
	return out
}

func syncScope(t *Theme, width, height, frame int) []string {
	body := nervScope(t, width-4, height-2, frame)
	return nervSectionBox(t, uiText("SYNC GRAPH", "GRÁFICO DE SINCRONIA"), "同調波形", strings.Join(body, "\n"), width)
}
