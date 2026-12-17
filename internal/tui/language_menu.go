package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const languageKey = "f2"

func (m *searchHomeModel) handleLanguageKey(key string) bool {
	if m.language == languageUnset {
		if key != languageKey || m.showHelp || m.sources != nil || m.themes != nil || m.clearing != clearNothing || (m.lists != nil && m.lists.entry != homeEntryNone) {
			return false
		}
		m.claimWelcome = nil
		m.welcomeFrame = 0
		m.language = currentLanguage()
		return true
	}

	switch key {
	case "up", "k", "home":
		m.language = languageEnglish
	case "down", "j", "end":
		m.language = languagePortuguese
	case "enter":
		m.applyLanguage(m.language)
		m.language = languageUnset
	case "esc", languageKey:
		m.language = languageUnset
	case "ctrl+c":
		m.err = ErrSearchHomeCancelled
	}
	return true
}

func (m *searchHomeModel) applyLanguage(lang interfaceLanguage) {
	err := m.saveLanguage(lang)
	selectedLanguage.Store(uint32(lang))
	m.searchPlaceholder = searchInputPlaceholder()
	m.input.Placeholder = m.searchPlaceholder
	switch {
	case m.listsLevelTwo():
		m.input.Placeholder = uiText(homeWorksPlaceholder, "Filtre esta lista. Enter abre o primeiro título.")
	case m.listsLevelOne():
		m.input.Placeholder = uiText(homeListsPlaceholder, "Filtre suas listas. Enter abre a primeira.")
	case m.onFavorites():
		m.input.Placeholder = uiText(favoritesPlaceholder, "Filtre seus favoritos. Enter abre o primeiro.")
	}
	if m.lists != nil {
		m.lists.setNameCopy()
	}
	if m.loadSources != nil {
		m.shell.Context = SourcesSummary(m.loadSources())
	}
	m.notice = ""
	if err != nil {
		m.notice = uiText("Language changed for this session. Could not save: ", "Idioma alterado nesta sessão. Não foi possível salvar: ") + singleLine(err.Error())
	}
}

func searchInputPlaceholder() string {
	return queryLengthHint("") + uiText(" of a title, or ", " do título, ou ") + drawGlyph("↓", uiText("down", "baixo")) + uiText(" to browse", " para navegar")
}

func (m *searchHomeModel) languageMenuView() string {
	width, _ := m.shell.ContentSize()
	rows := []string{m.theme.Primary.Render(uiText("LANGUAGE / IDIOMA", "IDIOMA / LANGUAGE"))}
	for _, option := range []struct {
		lang  interfaceLanguage
		label string
	}{
		{languageEnglish, "English"},
		{languagePortuguese, "Português (Brasil)"},
	} {
		cursor, marker := "  ", "[ ] "
		if option.lang == currentLanguage() {
			marker = "[x] "
		}
		if option.lang == m.language {
			cursor = "> "
		}
		line := ansi.Truncate(cursor+marker+option.label, width, "")
		if option.lang == m.language {
			line = m.theme.Selected.Render(line + strings.Repeat(" ", max(0, width-lipgloss.Width(line))))
		}
		rows = append(rows, line)
	}
	return strings.Join(rows, "\n")
}

func languageMenuHints() []Hint {
	return []Hint{
		{Key: "enter", Desc: uiText("apply", "aplicar"), Essential: true},
		{Key: "esc", Desc: uiText("cancel", "cancelar"), Essential: true},
		{Key: drawGlyph("↑↓", uiText("up/dn", "cima/baixo")), Desc: uiText("choose", "escolher")},
	}
}
