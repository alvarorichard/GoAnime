package tui

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
)

func classicSeriesBriefing(t *Theme, title, source, audio string, total int, tv bool, width int) string {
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
		lines = append(lines, classicNervLabelRule(t, width, "MAGI SYSTEM  //  "+nervStation(), 0))
	}
	return strings.Join(lines, "\n")
}

func (m *pickerModel) classicSortieSummary(width int) string {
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

func (m *pickerModel) classicSortieView(height int) string {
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
