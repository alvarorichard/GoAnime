package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func libraryHint() Hint { return Hint{Key: "f4", Desc: "downloads", Essential: true} }

func (m *downloadBrowser) hints() []Hint {
	back := Hint{Key: "esc", Desc: uiText("back", "voltar"), Essential: true}
	move := Hint{Key: drawGlyph("↑↓", "j/k"), Desc: uiText("move", "mover")}
	enter := Hint{Key: "enter", Essential: true}
	if m.shell.Width < 36 {
		back.Desc = ""
	}
	switch {
	case m.help || m.details:
		return []Hint{back, move}
	case m.confirm:
		enter.Desc = uiText("save", "salvar")
		return []Hint{enter, back}
	case m.locations || m.choosing && m.editing && !m.enteringPath:
		enter.Desc = uiText("open", "abrir")
		return []Hint{enter, move, back}
	case m.editing:
		enter.Desc = uiText("apply", "aplicar")
		if m.enteringPath {
			enter.Desc = uiText("review", "revisar")
		}
		return []Hint{enter, back, {Key: "ctrl+u", Desc: uiText("clear to start", "limpar até o início")}, {Key: helpKey, Desc: uiText("help", "ajuda")}}
	case m.choosing:
		enter.Desc = uiText("open", "abrir")
		switch m.rows[m.cursor].action {
		case useFolder:
			enter.Desc = uiText("use here", "usar aqui")
		case createFolder:
			enter.Desc = uiText("create", "criar")
		case upFolder:
			enter.Desc = uiText("parent", "subir")
		}
		return []Hint{enter, move,
			{Key: drawGlyph("←", "h"), Desc: uiText("parent", "acima")}, helpHint(), back}
	default:
		enter.Desc = uiText("open", "abrir")
		if len(m.rows) > 0 && m.rows[m.cursor].video != nil {
			enter.Desc = uiText("play", "assistir")
		}
		hints := []Hint{{Key: "/", Desc: uiText("find", "buscar")}, move,
			{Key: "tab", Desc: uiText("folders", "pastas")}, {Key: "o", Desc: uiText("sort", "ordenar")},
			{Key: "i", Desc: uiText("details", "detalhes")}, helpHint(), back}
		if len(m.rows) == 0 && m.filter == "" {
			enter.Desc = uiText("browse", "explorar")
		}
		if len(m.rows) > 0 || m.filter == "" {
			hints = append([]Hint{enter}, hints...)
		}
		return hints
	}
}

func (m *downloadBrowser) View() tea.View {
	w, h := m.shell.ContentSize()
	body := m.content(w, h)
	shell := m.shell
	if !m.choosing && !m.enteringPath && !m.confirm && !m.loading {
		shell.Context = videoCount(len(m.files))
	}
	hints := m.hints()
	if shell.Width < 32 && hints[0].Key == "enter" {
		hints = []Hint{{Key: "enter", Desc: hints[0].Desc + "  esc"}}
	}
	view := tea.NewView(shell.Render(body, hints))
	view.AltScreen = true
	view.WindowTitle = "GoAnime - Downloads"
	return view
}

func (m *downloadBrowser) content(w, h int) string {
	if m.help || m.confirm || m.details || m.enteringPath {
		return m.dialog(w, h)
	}
	t := &m.shell.Theme
	lines := m.toolbar(w, h)
	showSummary := !m.choosing || h >= 7 || m.status != "" || m.locations
	space := h - len(lines)
	if showSummary {
		space--
	}
	space = max(1, space)
	listWidth, places, preview := w, 0, 0
	if !Plain() && w >= 70 && space >= 5 {
		preview = min(w/3, 44)
		listWidth -= preview + 3
		if w >= 96 && !m.choosing && space >= 9 {
			places = 18
			listWidth -= places + 3
		}
	}
	divider := t.Border.Render(" " + drawGlyph("│", "|") + " ")
	gutter := strings.Repeat(divider+"\n", space-1) + divider
	body := m.list(listWidth, space)
	if places > 0 {
		body = lipgloss.JoinHorizontal(lipgloss.Top, m.places(places, space), gutter, body)
	}
	if preview > 0 {
		body = lipgloss.JoinHorizontal(lipgloss.Top, body, gutter, fitBlock(m.preview(preview), preview, space))
	}
	lines = append(lines, body)
	if showSummary {
		lines = append(lines, m.summary(w))
	}
	return strings.Join(lines, "\n")
}

func (m *downloadBrowser) location(label, compact, path string, w int) string {
	t := &m.shell.Theme
	if w < 36 {
		label = compact
	}
	return t.Header.Render(label) + " " + t.Text.Bold(true).Render(shortPath(m.prettyPath(path), w-ansi.StringWidth(label)-3))
}

func (m *downloadBrowser) toolbar(w, h int) []string {
	t := &m.shell.Theme
	var lines []string
	switch {
	case m.locations:
		lines = append(lines, t.Header.Render(uiText("PLACES AND DRIVES", "LOCAIS E DISCOS")))
	case m.editing:
		lines = append(lines, t.Header.Render(uiText("Find", "Buscar"))+" "+m.input.View())
	case m.choosing:
		lines = append(lines, m.location(uiText("OPEN FOLDER", "PASTA ABERTA"), uiText("OPEN", "ABERTA"), m.dir, w))
	default:
		lines = append(lines, m.location(uiText("DEFAULT FOLDER", "PASTA PADRÃO"), uiText("DEFAULT", "PADRÃO"), m.lib.Default(), w))
		if m.lib.Override != "" {
			lines = append(lines, m.location(uiText("THIS RUN (-o)", "NESTA SESSÃO (-o)"), "-o", m.lib.Override, w))
		}
	}
	if !m.editing && !m.locations && h >= 4 && (!m.choosing || h >= 6) {
		newFolder := Hint{Key: "n", Desc: uiText("New folder", "Nova pasta"), Essential: true}
		choose := Hint{Key: "d", Desc: uiText("Browse folders", "Explorar pastas"), Essential: true}
		restore := Hint{Key: "0", Desc: uiText("Restore original", "Restaurar original")}
		switch {
		case w >= 48 && !m.choosing:
			newFolder.Desc = uiText("New default folder", "Nova pasta padrão")
		case w < 38:
			choose.Desc = uiText("Browse", "Explorar")
			newFolder.Desc = uiText("New", "Nova")
		}
		actions := []Hint{choose, newFolder}
		if m.choosing {
			dots := uiText("Show hidden", "Exibir ocultas")
			if m.showHidden {
				dots = uiText("Hide dot folders", "Só pastas visíveis")
			}
			actions = []Hint{{Key: "tab", Desc: uiText("Places", "Locais"), Essential: true}, {Key: "/", Desc: uiText("Find", "Buscar")}, {Key: ".", Desc: dots}}
			if m.rows[m.cursor].action == openFolder {
				actions = append([]Hint{{Key: "s", Desc: uiText("Use", "Usar"), Essential: true}}, actions...)
			}
			if w >= 72 {
				actions = append(actions, newFolder)
			}
		}
		if m.lib.Saved != "" {
			actions = append(actions, restore)
		}
		lines = append(lines, renderHints(t, actions, w))
	}
	if h >= 8 && !Plain() {
		lines = append(lines, t.Border.Render(strings.Repeat(drawGlyph("─", "-"), w)))
	}
	return lines
}

func (m *downloadBrowser) pageSize() int {
	w, h := m.shell.ContentSize()
	return max(1, h-len(m.toolbar(w, h))-2)
}

func (m *downloadBrowser) prettyPath(path string) string {
	if m.details {
		return path
	}
	if path == m.lib.Home {
		return "~"
	}
	if rel, ok := strings.CutPrefix(path, m.lib.Home+string(filepath.Separator)); ok {
		return filepath.Join("~", rel)
	}
	return path
}

func shortPath(path string, width int) string {
	path = singleLine(path)
	if ansi.StringWidth(path) <= width {
		return path
	}
	if width < 5 {
		return ansi.Truncate(path, max(width, 0), "")
	}
	return "..." + ansi.TruncateLeft(path, ansi.StringWidth(path)-width+3, "")
}

func (m *downloadBrowser) summary(w int) string {
	t := &m.shell.Theme
	switch {
	case m.status != "":
		return t.Primary.Render(ansi.Truncate(singleLine(m.status), w, "..."))
	case m.loading && !m.choosing:
		return t.Soft.Render(uiText("Reading downloads...", "Lendo downloads..."))
	case len(m.rows) == 0:
		return t.Soft.Render(uiText("F1  Show shortcuts", "F1  Ver atalhos"))
	}
	row := m.rows[m.cursor]
	label := fmt.Sprintf("%d/%d", m.cursor+1, len(m.rows))
	if m.choosing {
		switch row.action {
		case useFolder:
			return t.Soft.Render(uiText("Enter  Review the destination before saving", "Enter  Revisar o destino antes de salvar"))
		case createFolder:
			return t.Soft.Render(uiText("Enter  Name a new subfolder", "Enter  Dar um nome à nova subpasta"))
		case showLocations:
			return t.Soft.Render(uiText("Browse this computer and mounted drives.", "Explorar o computador e os discos conectados."))
		}
		label = uiText("Path", "Caminho")
	} else if w >= 48 {
		label += "  " + FormatBytes(row.size)
	}
	return t.Primary.Render(label) + "  " + t.Soft.Render(shortPath(m.prettyPath(row.path), w-ansi.StringWidth(label)-2))
}

func videoCount(n int) string {
	if n == 1 {
		return uiText("1 video", "1 vídeo")
	}
	return fmt.Sprintf(uiText("%d videos", "%d vídeos"), n)
}

func (m *downloadBrowser) places(w, h int) string {
	t := &m.shell.Theme
	names := []string{uiText("All videos", "Todos os vídeos")}
	for _, root := range m.lib.Roots() {
		switch root {
		case m.lib.Default():
			names = append(names, uiText("Default folder", "Pasta padrão"))
		case m.lib.Standard:
			names = append(names, "Original")
		case m.lib.Saved:
			names = append(names, uiText("Saved folder", "Pasta salva"))
		default:
			names = append(names, uiText("This run (-o)", "Sessão (-o)"))
		}
	}
	lines := []string{t.Primary.Render(uiText("PLACES", "LOCAIS")) + t.Muted.Render("   [tab]")}
	for i, label := range names {
		row := t.Soft.Render("  " + label)
		if i == m.tab {
			row = t.Primary.Render(drawGlyph("● ", "* ") + label)
		}
		lines = append(lines, row)
	}
	var size int64
	for _, v := range m.files {
		size += v.Size
	}
	lines = append(lines, "", t.Primary.Render(uiText("LIBRARY", "BIBLIOTECA")), t.Text.Render(videoCount(len(m.files))), t.Soft.Render(FormatBytes(size)))
	if len(lines)+4 <= h {
		lines = append(lines, "", t.Primary.Render(uiText("ACTIONS", "AÇÕES")), t.Soft.Render(uiText("r  Refresh", "r  Atualizar")), t.Soft.Render(uiText("i  Details", "i  Detalhes")))
	}
	return fitBlock(strings.Join(lines, "\n"), w, h)
}

func (m *downloadBrowser) list(w, h int) string {
	t := &m.shell.Theme
	label := uiText("ALL VIDEOS", "TODOS OS VÍDEOS")
	if m.dir != "" {
		label = singleLine(filepath.Base(m.dir)) + "/"
	}
	sort := []string{uiText("Newest", "Recentes"), uiText("Name", "Nome"), uiText("Size", "Tamanho")}[m.order]
	switch {
	case m.locations:
		label, sort = uiText("OPEN A LOCATION", "ABRIR UM LOCAL"), ""
	case m.choosing:
		label, sort = uiText("CHOOSE DEFAULT FOLDER", "ESCOLHER PASTA PADRÃO"), ""
		if m.editing {
			label = shortPath(m.prettyPath(m.dir), w)
		}
	case m.editing:
		label = videoCount(len(m.rows))
	case m.filter != "":
		label = "/ " + singleLine(m.filter)
	}
	lines := []string{}
	if h >= 2 && (!m.choosing || h >= 5) {
		if w < 28 {
			sort = ""
		}
		metaw := lipgloss.Width(sort)
		line := ansi.Truncate(label, max(w-metaw-2, 1), "...")
		lines = append(lines, t.Primary.Render(line)+strings.Repeat(" ", max(w-metaw-lipgloss.Width(line), 0))+t.Muted.Render(sort))
	}
	rows := h - len(lines)
	start := max(0, min(m.cursor-rows/2, len(m.rows)-rows))
	for i := start; i < min(start+rows, len(m.rows)); i++ {
		row := m.rows[i]
		name, meta := singleLine(filepath.Base(row.path)), FormatBytes(row.size)
		style := t.Text
		if row.video == nil {
			name += "/"
			style = t.Primary
			meta = videoCount(row.count)
			if m.choosing {
				name, meta, style = singleLine(row.label), "", t.Text
				switch row.action {
				case useFolder:
					style, meta = t.Primary, "s"
				case createFolder:
					style, meta = t.Primary, "n"
				case upFolder:
					meta = drawGlyph("←", "h")
				case showLocations:
					meta = "tab"
				}
			}
		}
		if w < 28 {
			meta = ""
		}
		limit := max(w-lipgloss.Width(meta)-4, 1)
		if row.video != nil && lipgloss.Width(name) > limit && limit >= 16 {
			name = ansi.Truncate(name, limit/2, "") + shortPath(name, limit-limit/2)
		} else {
			name = ansi.Truncate(name, limit, drawGlyph("…", "..."))
		}
		pad := strings.Repeat(" ", max(w-lipgloss.Width(meta)-lipgloss.Width(name)-2, 0))
		if i == m.cursor {
			lines = append(lines, t.Selected.Render("> "+name+pad+meta))
		} else {
			lines = append(lines, style.Render("  "+name)+pad+t.Muted.Render(meta))
		}
	}
	if len(m.rows) == 0 {
		empty := uiText("No downloaded videos", "Nenhum vídeo baixado")
		next := uiText("Choose a folder with d or create one with n.", "Escolha uma pasta com d ou crie uma com n.")
		switch {
		case m.choosing:
			empty, next = uiText("No matching folder", "Nenhuma pasta encontrada"), uiText("Esc  Back to folders", "Esc  Voltar às pastas")
		case m.loading:
			empty, next = uiText("Reading files...", "Lendo arquivos..."), ""
		case m.filter != "" || m.editing:
			empty, next = uiText("No matches", "Nenhum resultado"), uiText("Esc  Back to videos", "Esc  Voltar aos vídeos")
		}
		lines = append(lines, t.Text.Render(empty), t.Soft.Render(ansi.Wordwrap(next, w, "")))
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return fitBlock(strings.Join(lines, "\n"), w, h)
}

func (m *downloadBrowser) preview(w int) string {
	t := &m.shell.Theme
	lines := []string{t.Primary.Render(uiText("DETAILS", "DETALHES"))}
	add := func(text string) { lines = append(lines, t.Soft.Render(ansi.Wrap(singleLine(text), w, "/\\"))) }
	switch {
	case m.choosing:
		lines[0] = t.Primary.Render(uiText("SELECTION", "SELEÇÃO"))
		if len(m.rows) == 0 {
			add(uiText("Try another name.", "Tente outro nome."))
			break
		}
		row := m.rows[m.cursor]
		if row.path != "" {
			add(row.path)
		}
		lines = append(lines, "")
		switch {
		case m.locations || m.editing:
			add(uiText("Enter opens the highlighted folder.", "Enter abre a pasta marcada."))
		case row.action == createFolder:
			add(uiText("Enter a name to create a folder here. Review before saving.", "Digite um nome para criar uma pasta aqui. Revise antes de salvar."))
		case row.action == upFolder:
			add(uiText("Return to the parent folder.", "Voltar para a pasta acima."))
		case row.action == showLocations:
			add(uiText("Jump to Home, your default folder or another drive.", "Acesse sua pasta pessoal, a pasta padrão ou outro disco."))
		case row.action == useFolder:
			add(uiText("Enter reviews this folder before saving.", "Enter mostra esta pasta para confirmação."))
		default:
			add(uiText("Enter opens this folder. Press s to choose it.", "Enter abre esta pasta. Use s para escolhê-la."))
		}
		lines = append(lines, "", t.Primary.Render(uiText("CURRENT DEFAULT", "PADRÃO ATUAL")))
		add(m.prettyPath(m.lib.Default()))
	case len(m.rows) == 0:
		add(uiText("Your downloads will appear here.", "Seus downloads aparecerão aqui."))
	default:
		row := m.rows[m.cursor]
		add(filepath.Base(row.path))
		if row.video != nil {
			lines = append(lines, "", t.Tag.Render(strings.ToUpper(strings.TrimPrefix(filepath.Ext(row.path), ".")))+" "+t.Text.Render(FormatBytes(row.size)))
			add(row.video.Modified.Format(uiText("2006-01-02 15:04", "02/01/2006 15:04")))
		} else {
			add(videoCount(row.count) + "  " + FormatBytes(row.size))
		}
		lines = append(lines, "", t.Primary.Render(uiText("LOCATION", "LOCAL")))
		path := row.path
		if row.video != nil {
			path = filepath.Dir(path)
		}
		add(m.prettyPath(path))
		if row.video != nil {
			lines = append(lines, "", t.Keycap.Render("enter")+t.Text.Render(uiText("  Play in mpv", "  Assistir no mpv")))
		} else {
			lines = append(lines, "", t.Primary.Render(uiText("VIDEOS", "VÍDEOS")))
			shown := 0
			for _, v := range m.files {
				if strings.HasPrefix(v.Path, row.path+string(filepath.Separator)) {
					add(filepath.Base(v.Path))
					shown++
					if shown == 4 {
						break
					}
				}
			}
		}
	}
	return strings.Join(lines, "\n")
}
