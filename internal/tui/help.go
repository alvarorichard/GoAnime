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
	return Hint{Key: helpKey, Desc: uiText("help", "ajuda"), Essential: true}
}

func closeHelpHints() []Hint {
	return []Hint{
		{Key: helpKey, Desc: uiText("close", "fechar"), Essential: true},
		{Key: "esc", Desc: uiText("close", "fechar"), Essential: true},
	}
}

func dialogHelp(theme *Theme, title string, hints []Hint) string {
	lines := []string{theme.Primary.Render(uiText("KEYS - ", "ATALHOS - ") + strings.ToUpper(singleLine(title)))}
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
		move = uiText("up/dn j k", "cima/baixo j k")
	}
	return []HelpRow{
		{Key: move, Desc: uiText("move", "mover")},
		{Key: "enter", Desc: uiText("open, play, resume", "abrir, reproduzir, retomar")},
		{Key: "esc", Desc: uiText("one step back", "voltar")},
		{Key: "ctrl+c", Desc: uiText("quit GoAnime", "sair do GoAnime")},
		{Key: helpKey, Desc: uiText("this help", "abrir ajuda")},
	}
}

// ListsHelp is the LISTS section of the KEYS overlay.
func listsHelp() []HelpRow {
	return []HelpRow{
		{Key: uiText("type", "digite"), Desc: uiText("filter the list", "filtrar a lista")},
		{Key: "g G", Desc: uiText("first, last", "primeiro, último")},
		{Key: "pgup pgdn", Desc: uiText("page", "mudar de página")},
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
		rows := append([]HelpRow{{Key: "esc", Desc: uiText("close help", "fechar ajuda")}}, this...)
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
	left := []HelpRow{{Key: uiText("EVERY SCREEN", "TODAS AS TELAS"), Desc: ""}}
	left = append(left, everyScreenHelp()...)
	left = append(left, HelpRow{}, HelpRow{Key: uiText("LISTS", "LISTAS"), Desc: ""})
	left = append(left, listsHelp()...)

	rightTitle := uiText("THIS SCREEN", "NESTA TELA")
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
	rows = append(rows, "", theme.PanelMuted.Render(uiText("esc never quits. ctrl+c always does.", "Esc volta. Ctrl+C sai do GoAnime.")))

	content := &panelContent{label: uiText("Keys", "Atalhos"), gloss: "キー", lines: rows}
	if Plain() {
		// Tela 9: help is plain text, no paper panel.
		return uiText("KEYS", "ATALHOS") + "\n\n" + strings.Join(rows, "\n")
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
