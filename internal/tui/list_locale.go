package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/list"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// localizedListView supplies the status and filter chrome for Portuguese.
// Bubble Tea's list exposes the item nouns, while its empty and filtered
// status messages are built in.
func localizedListView(m *list.Model) string {
	if currentLanguage() != languagePortuguese {
		return m.View()
	}
	count := len(m.VisibleItems())
	if !m.ShowStatusBar() {
		if count == 0 {
			return m.Styles.NoItems.Render("Nenhum resultado")
		}
		return m.View()
	}
	singular, plural := m.StatusBarItemName()
	noun := plural
	if count == 1 {
		noun = singular
	}
	var status string
	if count == 0 {
		status = m.Styles.StatusEmpty.Render("Nenhum resultado")
	} else {
		status = fmt.Sprintf("%d %s", count, noun)
		if m.FilterState() == list.FilterApplied {
			query := ansi.Truncate(strings.TrimSpace(m.FilterValue()), 10, "…")
			status = fmt.Sprintf("“%s” %s", query, status)
		}
	}
	if hidden := len(m.Items()) - count; hidden > 0 {
		status += m.Styles.DividerDot.String() + m.Styles.StatusBarFilterCount.Render(countOf(hidden, "oculto pelo filtro", "ocultos pelo filtro"))
	}

	var chrome []string
	if m.ShowFilter() && m.FilterState() == list.Filtering {
		chrome = append(chrome, m.Styles.TitleBar.Render(m.FilterInput.View()))
	} else if m.ShowTitle() && m.Title != "" {
		chrome = append(chrome, m.Styles.TitleBar.Render(ansi.Truncate(m.Title, m.Width(), "…")))
	}
	chrome = append(chrome, m.Styles.StatusBar.Render(status))
	if count == 0 {
		return lipgloss.JoinVertical(lipgloss.Left, chrome...)
	}

	body := *m
	body.SetShowTitle(false)
	body.SetShowFilter(false)
	body.SetShowStatusBar(false)
	header := lipgloss.JoinVertical(lipgloss.Left, chrome...)
	body.SetHeight(max(m.Height()-lipgloss.Height(header), 1))
	return lipgloss.JoinVertical(lipgloss.Left, header, body.View())
}
