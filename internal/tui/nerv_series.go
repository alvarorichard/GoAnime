package tui

import (
	"fmt"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"
)

var (
	nervStdout      = isStdoutTerminal
	nervANSI        = SupportsANSI
	nervSize        = term.GetSize
	nervInteractive = CanShowSpinner
)

// The normal terminal buffer reappears whenever a picker closes. Keep the
// briefing there, including while a source may open its own quality picker.
// These writes never take over stdin or move the cursor over earlier output.
func inlineNERV() (Theme, int, bool) {
	if !nervStdout() || !nervANSI(os.Stdout) {
		return Theme{}, 0, false
	}
	t := CurrentTheme()
	if !t.NERV {
		return Theme{}, 0, false
	}
	width, _, err := nervSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 {
		width = defaultShellWidth
	}
	return t, min(width, 112), true
}

// PrintSeriesBriefing reports whether it replaced the plain series message.
func PrintSeriesBriefing(title, source, audio string, total int, tv bool) bool {
	t, width, ok := inlineNERV()
	if ok {
		fmt.Println(seriesBriefing(&t, title, source, audio, total, tv, width))
	}
	return ok
}

func seriesBriefing(t *Theme, title, source, audio string, total int, tv bool, width int) string {
	kind := "ANIME"
	if tv {
		kind = uiText("TV SERIES", "SÉRIE DE TV")
	}
	count := fmt.Sprintf(uiText("%d EPISODES", "%d EPISÓDIOS"), total)
	if total == 1 {
		count = uiText("1 EPISODE", "1 EPISÓDIO")
	}
	name := singleLine(title)
	if width < 40 {
		return ansi.Truncate(t.Header.Render(nervName)+" "+t.Primary.Render(count)+"  "+t.Text.Render(name), width, "…")
	}
	info := kind
	for _, field := range []string{source, audio} {
		if value := singleLine(field); value != "" {
			info += "  /  " + value
		}
	}
	panelWidth := width
	if width >= 76 {
		panelWidth -= 32
	}
	digits := bigClock(fmt.Sprint(total))
	// The text count takes priority over the large figures.
	if lipgloss.Width(digits[0])+lipgloss.Width(count)+9 > panelWidth {
		digits = []string{"", "", ""}
	}
	details := []string{t.Text.Bold(true).Render(name), t.PanelLabel.Render(count), t.Muted.Render(info)}
	for i := range details {
		details[i] = t.Primary.Render(digits[i]) + t.Border.Render("  │  ") + details[i]
	}
	label := "NERV // " + uiText("MISSION FILE", "ARQUIVO DA MISSÃO")
	lines := nervSectionBox(t, label, "出動", strings.Join(details, "\n"), panelWidth)
	if width >= 76 {
		scope := syncScope(t, width-panelWidth-1, len(lines), 0)
		for i := range lines {
			lines[i] += " " + scope[i]
		}
		lines = append(lines, nervLabelRule(t, width, "MAGI SYSTEM  //  "+nervStation(), 0))
	}
	return strings.Join(lines, "\n")
}

// PrintNERVStatus keeps handoffs to the player and filesystem on the same
// console. Return false when the caller should use its usual message.
func PrintNERVStatus(label, detail string) bool {
	t, _, ok := inlineNERV()
	if ok {
		// Preserve repeated spaces in file paths.
		text := strings.NewReplacer("\r", " ", "\n", " ").Replace(ansi.Strip(detail))
		fmt.Println(t.Header.Render(singleLine(label)), t.Soft.Render(text))
	}
	return ok
}

func nervStation() string {
	switch ActiveThemeName() {
	case "evangelion-unit01":
		return "EVA-01"
	case "evangelion-unit02":
		return "EVA-02"
	default:
		return "TOKYO-3"
	}
}

const sortieMinWidth = 88

// sortieBoard shares the list's vertical budget with the episode instruments.
// Narrow windows keep the full-width list and the existing resume panel.
func (m *pickerModel) sortieBoard(width, height int) bool {
	return m.theme.NERV && m.options.Episodes != nil && width >= sortieMinWidth && height >= 12
}

func (m *pickerModel) sortieStrip(width, height int) bool {
	return m.theme.NERV && m.options.Episodes != nil && m.panel == nil && width >= 40 && width < sortieMinWidth && height >= 12
}

func (m *pickerModel) sortieSummary(width int) string {
	t := &m.theme
	lead := "MAGI"
	if item, ok := m.entries.SelectedItem().(pickEntry); ok {
		lead = fmt.Sprintf("EP.%02d", item.item.Episode)
		if ShowJapanese() {
			lead += "  " + episodeCard(item.item.Episode)
		}
	}
	return ansi.Truncate(t.Header.Render(lead)+"  "+t.Primary.Render(singleLine(m.options.Episodes.Title)), width, "…")
}

func (m *pickerModel) sortieView(height int) string {
	t, catalog := &m.theme, m.options.Episodes
	const inner = nervBoardWidth - 4
	entry, selected := m.entries.SelectedItem().(pickEntry)
	frame := frameNo()
	title := uiText("EPISODE", "EPISÓDIO")
	body := []string{t.Text.Bold(true).Render(singleLine(catalog.Title))}
	if selected {
		number := fmt.Sprintf("%02d", entry.item.Episode)
		title += " " + number
		info := []string{t.PanelLabel.Render(nervStation()), t.Soft.Render(entry.Title()), t.Muted.Render(singleLine(entry.item.Note))}
		if entry.item.Note == "" {
			detail := entry.Description()
			if detail == "" {
				detail = singleLine(m.options.Context)
			}
			info[2] = t.Muted.Render(detail)
		}
		for i, row := range bigClock(number) {
			body = append(body, t.Primary.Render(row)+t.Border.Render("  │  ")+info[i])
		}
	} else {
		body = append(body, t.Muted.Render(uiText("No matching episode", "Nenhum episódio encontrado")), "", "")
	}
	total := len(m.entries.Items())
	count := fmt.Sprintf(uiText("%d/%d WATCHED", "%d/%d VISTOS"), catalog.Watched, total)
	bar := nervBar(t, inner-lipgloss.Width(count)-2, float64(catalog.Watched)/float64(max(total, 1)), frame)
	body = append(body, t.PanelLabel.Render(count)+"  "+bar)
	out := nervSectionBox(t, title, episodeCard(entry.item.Episode), strings.Join(body, "\n"), nervBoardWidth)

	// Keep the saved playback clock ahead of decorative instrumentation.
	if m.panel != nil {
		if panel := fitPanel(t, m.panelContent(), nervBoardWidth, height-len(out)); panel != "" {
			out = append(out, strings.Split(panel, "\n")...)
		}
	}
	actions := m.actionsSection()
	if actions != "" && len(out)+lipgloss.Height(actions) <= height {
		out = append(out, strings.Split(fitBlock(actions, nervBoardWidth, height-len(out)), "\n")...)
	}
	if room := height - len(out); room >= 5 {
		out = append(out, syncScope(t, nervBoardWidth, min(room, 9), frame)...)
	}
	return strings.Join(out, "\n")
}
