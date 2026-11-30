package tui

import (
	"errors"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPortugueseSearchHomeUsesTheSameShortcutsAndScope(t *testing.T) {
	t.Setenv("GOANIME_LANG", "pt-BR")
	for _, plain := range []bool{false, true} {
		regPin(t, plain)
		m := homeWithSources(newFakeSources())
		_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
		view := func() string { return ansi.Strip(m.View().Content) }
		assert.Contains(t, view(), "Digite pelo menos 2 caracteres")
		assert.Contains(t, view(), "FAVORITOS")
		assert.Contains(t, view(), "INGLÊS")
		regPress(m, "type:n")
		assert.Contains(t, view(), "Digite 1 caractere a mais")
		regPress(m, "f1")
		assert.Contains(t, view(), "NESTA TELA")
		assert.Contains(t, view(), "escolher fontes")
		regPress(m, "esc", "ctrl+s")
		assert.Contains(t, view(), "Escolha onde o GoAnime busca")
		regPress(m, "esc", "tab", "type:a")
		assert.Equal(t, "buscar", hintsByKey(m)["enter"].Desc)
		require.True(t, regPress(m, "enter"))
		assert.Equal(t, SearchHomeResult{Action: HomeSearch, Query: "na", Scope: "ptbr"}, m.result)
	}
}

func TestUnsupportedInterfaceLanguageUsesEnglish(t *testing.T) {
	t.Setenv("GOANIME_LANG", "fr-FR")
	m := newSearchHomeModel(SearchHomeOptions{})
	assert.Contains(t, m.input.Placeholder, "Type at least 2 characters")
}

func TestLanguageMenuAppliesAndSavesWithoutChangingTheQuery(t *testing.T) {
	t.Setenv("GOANIME_LANG", "en")
	previous := selectedLanguage.Swap(0)
	t.Cleanup(func() { selectedLanguage.Store(previous) })
	regPin(t, true)
	path := filepath.Join(t.TempDir(), "goanime", "tui-language")
	m := newSearchHomeModel(SearchHomeOptions{})
	m.saveLanguage = func(lang interfaceLanguage) error { return writeInterfaceLanguage(path, lang) }
	_, _ = m.Update(tea.WindowSizeMsg{Width: 52, Height: 16})
	view := func() string { return ansi.Strip(m.View().Content) }
	assert.Contains(t, view(), "language")

	regPress(m, "type:fri", "left", "f2")
	assert.Contains(t, view(), "> [x] English")
	assert.Contains(t, view(), "Português (Brasil)")
	regPress(m, "down", "esc")
	assert.Equal(t, languageUnset, readInterfaceLanguage(path))
	assert.Equal(t, languageEnglish, currentLanguage())

	regPress(m, "f2", "down")
	_, _ = m.Update(tea.PasteMsg{Content: "ignored"})
	regPress(m, "enter")
	assert.Equal(t, languagePortuguese, readInterfaceLanguage(path))
	assert.Contains(t, view(), "idioma")
	assert.Contains(t, m.input.Placeholder, "Digite pelo menos 2 caracteres")
	assert.Equal(t, "fri", m.input.Value())
	assert.Equal(t, 2, m.input.Position())

	regPress(m, "f2")
	assert.Contains(t, view(), "> [x] Português (Brasil)")
	regPress(m, "up", "enter")
	assert.Equal(t, languageEnglish, readInterfaceLanguage(path))
	assert.Contains(t, view(), "language")
}

func TestLanguageMenuReportsSaveFailure(t *testing.T) {
	t.Setenv("GOANIME_LANG", "en")
	previous := selectedLanguage.Swap(0)
	t.Cleanup(func() { selectedLanguage.Store(previous) })
	m := newSearchHomeModel(SearchHomeOptions{})
	m.saveLanguage = func(interfaceLanguage) error { return errors.New("disk full") }
	regPress(m, "f2", "down", "enter")
	assert.Equal(t, languagePortuguese, currentLanguage())
	assert.Contains(t, m.notice, "Não foi possível salvar")
}
