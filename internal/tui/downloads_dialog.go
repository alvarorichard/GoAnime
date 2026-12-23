package tui

import (
	"fmt"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func downloadDialogWidth(w int) int {
	if w < 44 || Plain() {
		return w
	}
	return min(66, w-8)
}

func downloadInputWidth(w int) int {
	return max(1, min(w-10, downloadDialogWidth(w)-4))
}

// Scroll the whole text, including wrapped paths, even on a short terminal.
func (m *downloadBrowser) scrollKey(key string) bool {
	w, h := m.shell.ContentSize()
	page := max(1, h-1)
	switch key {
	case "up", "k":
		m.scroll--
	case "down", "j":
		m.scroll++
	case "pgup":
		m.scroll -= page
	case "pgdown":
		m.scroll += page
	case "home", "g":
		m.scroll = 0
	case "end", "G":
		m.scroll = lipgloss.Height(m.dialogText(downloadDialogWidth(w), h))
	default:
		return false
	}
	m.scroll = max(0, min(m.scroll, lipgloss.Height(m.dialogText(downloadDialogWidth(w), h))-page))
	return true
}

func (m *downloadBrowser) dialog(w, h int) string {
	inner := downloadDialogWidth(w)
	block := m.dialogText(inner, h)
	height := lipgloss.Height(block)
	switch {
	case height > h && h > 1 && (m.confirm || m.details || m.help):
		lines := strings.Split(block, "\n")
		count := h - 1
		start := min(m.scroll, len(lines)-count)
		info := fmt.Sprintf("%s  %d-%d/%d", drawGlyph("↑↓", "j/k"), start+1, start+count, len(lines))
		block = strings.Join(lines[start:start+count], "\n") + "\n" + m.shell.Theme.Primary.Render(info)
	case Plain():
		return block
	case inner < w && height+4 <= h:
		t := &m.shell.Theme
		style := t.Border.Border(lipgloss.NormalBorder()).BorderForeground(t.Border.GetForeground()).Padding(1, 2)
		if t.NERV {
			style = style.Border(lipgloss.ThickBorder()).BorderForeground(t.Primary.GetForeground())
		}
		block = style.Width(inner + 6).Render(block)
	}
	if Plain() {
		return block
	}
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, block)
}

func (m *downloadBrowser) dialogText(w, h int) string {
	t := &m.shell.Theme
	switch {
	case m.help:
		return m.shortcuts(w)
	case m.details:
		return m.preview(w)
	}
	var lines []string
	gap := func() {
		if h >= 13 && !Plain() {
			lines = append(lines, "")
		}
	}
	note := func(s string) { lines = append(lines, t.Soft.Render(ansi.Wrap(s, w, ""))) }
	path := func(s string) {
		// Preserve significant spaces in a path shown for confirmation.
		s = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, s)
		lines = append(lines, t.Text.Bold(true).Render(ansi.Hardwrap(s, w, true)))
	}
	if m.confirm {
		title, target := uiText("Set as default folder?", "Definir como pasta padrão?"), m.pending
		if target == "" {
			title, target = uiText("Restore original folders?", "Restaurar pastas originais?"), m.lib.Standard
		}
		lines = append(lines, t.Primary.Render(ansi.Wordwrap(title, w, "")))
		gap()
		if m.status != "" {
			note(singleLine(m.status))
		}
		if w < 44 || h < 8 {
			target = m.prettyPath(target)
		}
		path(target)
		gap()
		if m.lib.Override != "" {
			note(uiText("Takes effect next run. This run uses -o.", "Vale na próxima execução. Esta sessão usa -o."))
		} else if m.lib.Env != "" {
			note(uiText("GOANIME_DOWNLOAD_DIR is set and wins over this folder.", "GOANIME_DOWNLOAD_DIR está definida e tem prioridade sobre esta pasta."))
		}
		note(uiText("Applies to future downloads. Existing files stay in place.", "Vale para os próximos downloads. Nenhum arquivo será movido."))
		if h >= 12 && w >= 38 {
			gap()
			lines = append(lines, t.Header.Render(uiText("Enter  Save default", "Enter  Salvar padrão"))+"   "+t.Keycap.Render(uiText("Esc  Back", "Esc  Voltar")))
		}
		return strings.Join(lines, "\n")
	}
	title := uiText("NEW DEFAULT FOLDER", "NOVA PASTA PADRÃO")
	lines = append(lines, t.Primary.Render(title))
	gap()
	if h >= 8 && w >= 32 {
		note(uiText("Type a name to create a folder here, or paste a path.", "Digite um nome para criar uma pasta aqui ou cole um caminho."))
	}
	lines = append(lines, t.Primary.Render("> ")+m.input.View())
	if m.status != "" {
		lines = append(lines, t.Primary.Render(ansi.Wrap(singleLine(m.status), w, "")))
	} else {
		gap()
		if h >= 7 {
			lines = append(lines, t.Muted.Render(uiText("Destination", "Destino")))
		}
		lines = append(lines, t.Text.Bold(true).Render(shortPath(m.prettyPath(m.draftPath()), w)))
		if h >= 10 && w >= 44 {
			gap()
			note(uiText("Example  Anime/Season 1", "Exemplo  Animes/Temporada 1"))
			note(uiText("Missing folders are created only when you confirm.", "As pastas que faltam só serão criadas após a confirmação."))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *downloadBrowser) shortcuts(w int) string {
	t := &m.shell.Theme
	lines := []string{t.Primary.Render(uiText("DEFAULT FOLDER", "PASTA PADRÃO"))}
	add := func(key, text string) {
		gap := max(1, min(10, w/3)-len(key))
		prefix := t.Keycap.Render(key) + strings.Repeat(" ", gap)
		body := ansi.Wrap(text, max(1, w-lipgloss.Width(prefix)), "")
		lines = append(lines, prefix+t.Text.Render(strings.ReplaceAll(body, "\n", "\n"+strings.Repeat(" ", lipgloss.Width(prefix)))))
	}
	add("n", uiText("New folder or path", "Nova pasta ou caminho"))
	add("d", uiText("Browse folders", "Escolher pasta"))
	add("tab", uiText("Places and drives in the folder picker", "Locais e discos no seletor de pastas"))
	add("/", uiText("Find subfolders in the open folder", "Buscar subpastas na pasta aberta"))
	add("s", uiText("Select highlighted folder", "Usar pasta marcada"))
	add(".", uiText("Toggle hidden folders", "Exibir ou ocultar pastas ocultas"))
	add("0", uiText("Restore original folders", "Restaurar pastas originais"))
	lines = append(lines, "", t.Primary.Render(uiText("LIBRARY", "BIBLIOTECA")))
	add("j / k", uiText("Down / up", "Descer / subir"))
	add("enter", uiText("Open or play", "Abrir ou assistir"))
	add("h / l", uiText("Parent / open", "Subir / abrir"))
	add("tab", uiText("Switch folders", "Alternar pastas"))
	add("/", uiText("Find videos", "Buscar vídeos"))
	add("o", uiText("Sort by date, name or size", "Ordenar por data, nome ou tamanho"))
	add("i", uiText("Details", "Detalhes"))
	add("r", uiText("Refresh", "Atualizar"))
	add("esc", uiText("Go back", "Voltar"))
	add("q", uiText("Close downloads", "Fechar downloads"))
	return strings.Join(lines, "\n")
}
