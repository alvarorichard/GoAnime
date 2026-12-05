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

func TestPortugueseResultsKeepTitlesAndSourcesIntact(t *testing.T) {
	t.Setenv("GOANIME_LANG", "pt-BR")
	regPin(t, false)
	m, favs := (regResScene{query: "Frieren"}).build(t, regSize{140, 40})
	assert.Equal(t, "GoAnime - Resultados", m.View().WindowTitle)
	assert.Contains(t, regRenderRes(m), "RESULTADOS")
	assert.Contains(t, regRenderRes(m), "6 versões")
	assert.Contains(t, regRenderRes(m), "Frieren")
	assert.Contains(t, regRenderRes(m), "Inglês")
	assert.Contains(t, regRenderRes(m), "Filme")
	assert.Equal(t, "Digite para filtrar os resultados", m.results.FilterInput.Placeholder)
	assert.Contains(t, m.results.Items()[0].FilterValue(), "Inglês")
	assert.Contains(t, m.results.Items()[1].FilterValue(), "Filme")

	regPress(m, "f1")
	assert.Contains(t, regRenderRes(m), "NESTA TELA · RESULTADOS")
	assert.Contains(t, regRenderRes(m), "escolher versão")
	regPress(m, "esc", "right", "ctrl+f")
	require.Len(t, favs.toggles, 1)
	assert.Equal(t, "frieren", favs.toggles[0].Key)
	assert.Equal(t, "Anime", favs.toggles[0].Media)
	require.True(t, regPress(m, "enter"))
	assert.Equal(t, "HiAnime", m.selected.Source)
}

func TestPortugueseResultListPickerPreservesCustomNames(t *testing.T) {
	t.Setenv("GOANIME_LANG", "pt-BR")
	regPin(t, true)
	m := pkOpen(t, pkNewLists())
	view := func() string { return pkScreen(m) }
	assert.Contains(t, view(), "Adicionar")
	assert.Contains(t, view(), "Criar lista")
	assert.Contains(t, view(), "Favoritos")
	assert.Contains(t, view(), "Weekend")
	regPress(m, "enter")
	assert.Contains(t, view(), "Nome da lista")
	assert.Contains(t, view(), "Maratona de fim de semana")
}

func TestPortuguesePickerFilterAndSubtitleScreen(t *testing.T) {
	t.Setenv("GOANIME_LANG", "pt-BR")
	regPin(t, true)
	m := newPickerModel([]PickItem{{Label: "Akira"}, {Label: "Paprika"}}, PickOptions{Breadcrumb: "Playback > Next"})
	m.entries.SetFilterText("zzzz")
	view := ansi.Strip(m.View().Content)
	assert.Contains(t, view, "Nenhum resultado")
	assert.Contains(t, view, "2 ocultos pelo filtro")
	assert.Contains(t, view, "A SEGUIR")
	m.entries.SetFilterText("Akira")
	assert.Contains(t, ansi.Strip(m.View().Content), "Akira")
	require.Len(t, m.entries.VisibleItems(), 1)
	assert.Equal(t, 0, m.entries.SelectedItem().(pickEntry).index)

	sub := newSubtitlesModel(subtitleTestOptions())
	_, _ = sub.Update(tea.WindowSizeMsg{Width: 100, Height: 32})
	view = ansi.Strip(sub.View().Content)
	for _, text := range []string{"LEGENDAS", "Inglês", "Português (Brasil)", "Sem legendas", "Usar esta opção durante a sessão", "Namakura Gatana"} {
		assert.Contains(t, view, text)
	}
}

func TestPortugueseSourceReasonsTransferAndForms(t *testing.T) {
	t.Setenv("GOANIME_LANG", "pt-BR")
	assert.Equal(t, "temporariamente indisponível (HTTP 503)", SourceReasonText("is temporarily unavailable (HTTP 503)"))
	assert.Equal(t, "desativada por padrão; requer cfsolve para verificar o acesso pelo Cloudflare (docs/CFSOLVE.md)", SourceReasonText("off by default; needs cfsolve to pass Cloudflare (docs/CFSOLVE.md)"))
	assert.Contains(t, ansi.Strip(RenderTransfer(&Transfer{State: TransferDone}, 80)), "Concluído")
	assert.Equal(t, "confirmar", FormKeyMap().Confirm.Submit.Help().Desc)
}
