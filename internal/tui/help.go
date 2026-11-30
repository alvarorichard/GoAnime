package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const helpKey = "f1"

// F1 also works inside an editor. Outside the overlay, the screen decides
// whether a question mark opens help or types into its current field.
func handleHelpKey(key string, open *bool) bool {
	if key == helpKey {
		*open = !*open
		return true
	}
	if !*open || key == "ctrl+c" {
		return false
	}
	if key == "esc" || key == "?" {
		*open = false
	}
	return true
}

func helpHint() Hint {
	return Hint{Key: helpKey, Desc: "help", Essential: true}
}

func closeHelpHints() []Hint {
	return []Hint{
		{Key: helpKey, Desc: "close", Essential: true},
		{Key: "esc", Desc: "close", Essential: true},
	}
}

func dialogHelp(theme *Theme, title string, hints []Hint) string {
	lines := []string{theme.Primary.Render("KEYS - " + strings.ToUpper(singleLine(title)))}
	for _, h := range hints {
		lines = append(lines, theme.Keycap.Render(h.Key)+" "+theme.Text.Render(h.Desc))
	}
	return strings.Join(lines, "\n")
}

// HelpRow is one key and what it does in the KEYS overlay.
type HelpRow struct {
	Key  string
	Desc string
}

// Help for every screen, from the design's KEYS overlay (tela 10): esc takes
// one step back and never quits; ctrl+c always quits GoAnime.
func everyScreenHelp() []HelpRow {
	move := "↑↓ j k"
	if Plain() {
		move = "up/dn j k"
	}
	return []HelpRow{
		{Key: move, Desc: "move"},
		{Key: "enter", Desc: "open, play, resume"},
		{Key: "esc", Desc: "one step back"},
		{Key: "ctrl+c", Desc: "quit GoAnime"},
		{Key: helpKey, Desc: "this help"},
	}
}

// ListsHelp is the LISTS section of the KEYS overlay.
func listsHelp() []HelpRow {
	return []HelpRow{
		{Key: "type", Desc: "filter the list"},
		{Key: "g G", Desc: "first, last"},
		{Key: "pgup pgdn", Desc: "page"},
	}
}

// RenderHelp draws the KEYS overlay for a screen: the shared keys on the
// left, this screen's keys and the extra sections on the right, and the
// "esc never quits" promise at the bottom. screen names the current screen
// ("RESULTS", "EPISODES"), this lists its keys, extra adds sections such as
// EPISODES download keys. Small terminals get a single column of keys.
func RenderHelp(theme *Theme, screen string, this []HelpRow, extra map[string][]HelpRow, width, maxHeight int) string {
	// Below 60 cells the two columns clip the screen-specific keys.
	if width < 60 {
		rows := append([]HelpRow{{Key: "esc", Desc: "close help"}}, this...)
		if len(this) == 0 {
			rows = append(rows, listsHelp()...)
		}
		for _, name := range sortedKeys(extra) {
			rows = append(rows, extra[name]...)
		}
		var hints []Hint
		for _, row := range rows {
			hints = append(hints, Hint{Key: row.Key, Desc: row.Desc})
		}
		return dialogHelp(theme, screen, hints)
	}
	left := []HelpRow{{Key: "EVERY SCREEN", Desc: ""}}
	left = append(left, everyScreenHelp()...)
	left = append(left, HelpRow{}, HelpRow{Key: "LISTS", Desc: ""})
	left = append(left, listsHelp()...)

	rightTitle := "THIS SCREEN"
	if screen = singleLine(screen); screen != "" {
		sep := " · "
		if Plain() {
			sep = " - "
		}
		rightTitle += sep + strings.ToUpper(screen)
	}
	right := append([]HelpRow{{Key: rightTitle, Desc: ""}}, this...)
	names := sortedKeys(extra)
	for _, name := range names {
		right = append(right, HelpRow{}, HelpRow{Key: name, Desc: ""})
		right = append(right, extra[name]...)
	}

	keyWidth := func(rows []HelpRow) int {
		w := 0
		for _, r := range rows {
			if r.Desc == "" {
				continue
			}
			w = max(w, lipgloss.Width(r.Key))
		}
		return w
	}
	lw, rw := keyWidth(left), keyWidth(right)

	renderRow := func(r HelpRow, kw int) string {
		if r.Key == "" {
			return ""
		}
		if r.Desc == "" {
			return theme.PanelMuted.Render(r.Key)
		}
		key := theme.PanelCode.Render(" " + r.Key + strings.Repeat(" ", max(kw-lipgloss.Width(r.Key), 0)) + " ")
		return key + "  " + theme.PanelText.Render(r.Desc)
	}

	height := max(len(left), len(right))
	rows := make([]string, 0, height+2)
	for i := 0; i < height; i++ {
		l, r := "", ""
		if i < len(left) {
			l = renderRow(left[i], lw)
		}
		if i < len(right) {
			r = renderRow(right[i], rw)
		}
		rows = append(rows, rstrip(l+"    "+r))
	}
	rows = append(rows, "", theme.PanelMuted.Render("esc never quits. ctrl+c always does."))

	content := &panelContent{label: "Keys", gloss: "キー", lines: rows}
	if Plain() {
		// Tela 9: help is plain text, no paper panel.
		return "KEYS\n\n" + strings.Join(rows, "\n")
	}
	if panel := fitPanel(theme, content, width, maxHeight); panel != "" {
		return panel
	}
	return strings.Join(rows, "\n")
}

func rstrip(s string) string {
	return strings.TrimRight(s, " ")
}

func sortedKeys(m map[string][]HelpRow) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}
