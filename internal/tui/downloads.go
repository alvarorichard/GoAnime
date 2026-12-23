package tui

import (
	"cmp"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/alvarorichard/Goanime/v2/internal/downloads"
)

// Wired once by main. The library works without network providers or a tracker.
type downloadHost struct {
	lib  *downloads.Library
	play func(string) (*exec.Cmd, error)
}

var (
	localDownloads       downloadHost
	downloadsInteractive = CanShowSpinner
	runDownloads         = runAnimated
)

func ConfigureDownloads(lib *downloads.Library, play func(string) (*exec.Cmd, error)) {
	localDownloads = downloadHost{lib, play}
}

func BrowseDownloads() error {
	if !downloadsInteractive() || localDownloads.lib == nil {
		return errors.New("the download browser requires a terminal")
	}
	return RunClean(func() error {
		_, err := runDownloads(newDownloads(localDownloads))
		return err
	})
}

type libraryRow struct {
	action folderAction
	label  string
	path   string
	size   int64
	count  int // nonzero for a directory containing videos
	video  *downloads.Video
}

type downloadBrowser struct {
	downloadHost
	shell                      Shell
	files                      []downloads.Video
	rows                       []libraryRow
	cursor, tab, order         int
	dir, filter, status        string
	previousDir                string
	previousCursor             int
	folderList                 []libraryRow
	folderCursor               int
	locations                  bool
	input                      textinput.Model
	editing, choosing, confirm bool
	enteringPath, showHidden   bool
	help, details, loading     bool
	closed, embedded           bool
	pending                    string
	generation                 int
	scroll                     int
}

type libraryScan struct {
	owner      *downloadBrowser
	generation int
	files      []downloads.Video
	err        error
}

type localPlaybackDone struct{ err error }

func newDownloads(host downloadHost) *downloadBrowser {
	theme := CurrentTheme()
	input := textinput.New()
	input.SetStyles(homeInputStyles(&theme))
	input.Prompt = ""
	input.SetVirtualCursor(true)
	return &downloadBrowser{downloadHost: host, shell: NewShell(&theme, "Downloads"), input: input}
}

func (m *downloadBrowser) Init() tea.Cmd {
	m.loading = true
	m.generation++
	gen, roots := m.generation, m.lib.Roots()
	return func() tea.Msg {
		files, err := downloads.Scan(roots)
		return libraryScan{m, gen, files, err}
	}
}

// A library overlay keeps the calling screen alive, including its search
// text, filter, cursor and any pending asynchronous responses.
func updateLibrary(panel **downloadBrowser, shell *Shell, msg tea.Msg) (tea.Cmd, bool) {
	if *panel == nil {
		key, ok := msg.(tea.KeyPressMsg)
		if !ok || (key.String() != "f4" && key.String() != "ctrl+o") || localDownloads.lib == nil {
			return nil, false
		}
		m := newDownloads(localDownloads)
		m.embedded = true
		m.shell.Resize(shell.Width, shell.Height)
		*panel = m
		return m.Init(), true
	}
	m := *panel
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		_, _ = m.Update(v)
		return nil, false
	case tea.KeyPressMsg:
		if v.String() == "ctrl+c" {
			*panel = nil
			return nil, false
		}
	case tea.PasteMsg, libraryScan, localPlaybackDone:
	default:
		return nil, false
	}
	_, cmd := m.Update(msg)
	if m.closed {
		*panel = nil
	}
	return cmd, true
}

func (m *downloadBrowser) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.shell.Resize(v.Width, v.Height)
		w, _ := m.shell.ContentSize()
		m.input.SetWidth(downloadInputWidth(w))
	case libraryScan:
		if v.owner == m && v.generation == m.generation {
			m.loading = false
			m.files = v.files
			if v.err != nil {
				m.status = v.err.Error()
			}
			if !m.choosing {
				m.rebuild()
			}
		}
	case localPlaybackDone:
		if v.err != nil {
			m.status = v.err.Error()
		}
	case tea.KeyPressMsg:
		if v.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if (m.help || m.details || m.confirm) && m.scrollKey(v.String()) {
			return m, nil
		}
		if handleHelpKey(v.String(), &m.help) {
			m.scroll = 0
			return m, nil
		}
		if m.confirm {
			cmd := m.confirmKey(v.String())
			return m, cmd
		}
		if !m.editing {
			cmd := m.browseKey(v.String())
			return m, cmd
		}
		if m.choosing && !m.enteringPath && m.folderSearchKey(v.String()) {
			return m, nil
		}
		switch v.String() {
		case "esc":
			m.editing = false
			if !m.enteringPath {
				m.rebuild()
			}
			m.enteringPath = false
			m.status = ""
			return m, nil
		case "enter":
			cmd := m.submit()
			return m, cmd
		}
	}
	if m.editing && !m.help {
		var cmd tea.Cmd
		before := m.input.Value()
		m.input, cmd = m.input.Update(msg)
		if before == m.input.Value() {
			return m, cmd
		}
		m.status = ""
		if m.choosing && !m.enteringPath {
			m.filterFolders()
		} else if !m.enteringPath {
			m.cursor = 0
			m.rebuild()
		}
		return m, cmd
	}
	return m, nil
}

func (m *downloadBrowser) edit(value string) tea.Cmd {
	m.editing = true
	w, _ := m.shell.ContentSize()
	m.input.SetWidth(downloadInputWidth(w))
	m.input.SetValue(value)
	m.input.CursorEnd()
	return m.input.Focus()
}

func (m *downloadBrowser) pathBase() string {
	if m.choosing {
		return m.dir
	}
	return m.lib.Home
}

func (m *downloadBrowser) draftPath() string {
	value := filepath.FromSlash(m.input.Value())
	if value == "~" || strings.HasPrefix(value, "~"+string(filepath.Separator)) {
		return filepath.Join(m.lib.Home, value[1:])
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Join(m.pathBase(), value)
}

func (m *downloadBrowser) submit() tea.Cmd {
	value := m.input.Value()
	if m.enteringPath {
		if strings.TrimSpace(value) == "" {
			m.status = uiText("Enter a folder name", "Digite o nome da pasta")
			return nil
		}
		resolved, err := m.lib.ResolveChild(m.pathBase(), m.draftPath())
		if err != nil {
			m.status = uiText("Choose a folder under the open location without symlinks.", "Use uma pasta dentro do local aberto, sem links simbólicos.")
			return nil
		}
		m.confirm, m.pending = true, resolved
	} else {
		m.filter = value
	}
	m.editing = false
	if !m.enteringPath {
		m.rebuild()
	}
	m.status = ""
	return nil
}

func (m *downloadBrowser) confirmKey(key string) tea.Cmd {
	m.scroll = 0
	switch key {
	case "esc", "n":
		m.confirm = false
		m.status = ""
		m.editing = m.enteringPath
	case "enter", "y":
		var err error
		if m.pending == "" {
			err = m.lib.Save("")
		} else {
			err = m.lib.SaveSelection(m.pathBase(), m.pending, m.enteringPath)
		}
		if err != nil {
			m.status = uiText("Could not save. ", "Não foi possível salvar. ") + folderError(err)
			return nil
		}
		m.confirm, m.enteringPath = false, false
		m.allFiles()
		m.status = uiText("Default folder saved.", "Pasta padrão salva.")
		if m.lib.Override != "" {
			m.status = uiText("Saved for next run. -o is active.", "Salva para a próxima execução. -o está ativo.")
		} else if m.lib.Env != "" {
			m.status = uiText("Saved. GOANIME_DOWNLOAD_DIR still wins.", "Salva. GOANIME_DOWNLOAD_DIR tem prioridade.")
		}
		return m.Init()
	}
	return nil
}

func (m *downloadBrowser) allFiles() {
	m.dir, m.filter = "", ""
	m.tab, m.cursor = 0, 0
	m.choosing, m.locations, m.folderList = false, false, nil
	m.rebuild()
}

func (m *downloadBrowser) browseKey(key string) tea.Cmd {
	m.status = ""
	if m.details {
		m.details = false
		m.scroll = 0
		return nil
	}
	switch key {
	case "?":
		m.help = true
	case "i":
		m.details = len(m.rows) > 0
	case "q", "f4", "ctrl+o":
		return m.close()
	case "esc":
		return m.goBack()
	case "up", "k":
		m.cursor--
	case "down", "j":
		m.cursor++
	case "pgup":
		m.cursor -= m.pageSize()
	case "pgdown":
		m.cursor += m.pageSize()
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = len(m.rows) - 1
	case "left", "backspace", "h":
		m.parent()
	case "enter", "right", "l":
		return m.openRow()
	case "tab":
		m.switchLocation()
	case "/":
		if !m.choosing {
			return m.edit(m.filter)
		}
		if !m.locations {
			m.folderCursor = m.cursor
			cmd := m.edit("")
			m.filterFolders()
			return cmd
		}
	case "r":
		if !m.choosing {
			if m.loading {
				return nil
			}
			return m.Init()
		}
		m.folders(m.dir)
	case "o":
		if !m.choosing {
			m.order = (m.order + 1) % 3
			m.cursor = 0
			m.rebuild()
		}
	case "d":
		if m.choosing {
			m.leaveFolders()
		} else {
			m.folders(m.lib.Home)
		}
	case ".":
		if m.choosing && !m.locations {
			m.showHidden = !m.showHidden
			m.folders(m.dir)
		}
	case "s":
		if m.choosing {
			if m.locations || m.rows[m.cursor].action != openFolder {
				return m.openRow()
			}
			m.confirm, m.pending = true, m.rows[m.cursor].path
		}
	case "n":
		if !m.locations {
			return m.folderCommand(libraryRow{action: createFolder})
		}
	case "0":
		m.confirm, m.pending = true, ""
	}
	m.cursor = max(0, min(m.cursor, len(m.rows)-1))
	return nil
}

func (m *downloadBrowser) goBack() tea.Cmd {
	switch {
	case m.locations:
		m.toggleLocations()
	case m.choosing:
		m.leaveFolders()
	case m.filter != "":
		m.filter = ""
		m.cursor = 0
		m.rebuild()
	case m.dir != "":
		m.parent()
	default:
		return m.close()
	}
	return nil
}

func (m *downloadBrowser) switchLocation() {
	if m.choosing {
		m.toggleLocations()
		return
	}
	roots := m.lib.Roots()
	m.tab = (m.tab + 1) % (len(roots) + 1)
	m.dir = ""
	if m.tab > 0 {
		m.dir = roots[m.tab-1]
	}
	m.cursor, m.filter = 0, ""
	m.rebuild()
}

func (m *downloadBrowser) close() tea.Cmd {
	m.closed = true
	if m.embedded {
		return nil
	}
	return tea.Quit
}

func (m *downloadBrowser) openRow() tea.Cmd {
	if len(m.rows) == 0 {
		if !m.choosing && m.filter == "" {
			m.folders(m.lib.Home)
		}
		return nil
	}
	row := m.rows[m.cursor]
	switch {
	case m.choosing:
		return m.folderCommand(row)
	case row.video == nil:
		m.dir, m.cursor, m.filter = row.path, 0, ""
		m.rebuild()
	default:
		path, err := m.lib.MediaDir(filepath.Dir(row.path))
		if err != nil {
			m.status = err.Error()
			return nil
		}
		path = filepath.Join(path, filepath.Base(row.path))
		if info, statErr := os.Lstat(path); statErr != nil || !info.Mode().IsRegular() {
			m.status = uiText("File unavailable. Press r to refresh.", "Arquivo indisponível. Pressione r para atualizar.")
			return nil
		}
		cmd, err := m.play(path)
		if err != nil {
			m.status = err.Error()
			return nil
		}
		return tea.ExecProcess(cmd, playbackResult)
	}
	return nil
}

func playbackResult(err error) tea.Msg { return localPlaybackDone{err} }

func (m *downloadBrowser) parent() {
	old := m.dir
	switch {
	case m.locations || m.choosing && filepath.Dir(m.dir) == m.dir:
		m.toggleLocations()
		return
	case m.choosing:
		m.folders(filepath.Dir(m.dir))
	case m.tab == 0:
		return
	case m.dir == m.lib.Roots()[m.tab-1]:
		m.allFiles()
		return
	default:
		m.dir, m.filter, m.cursor = filepath.Dir(m.dir), "", 0
		m.rebuild()
	}
	for i, r := range m.rows {
		if r.path == old || (m.choosing && r.action == openFolder && filepath.Base(r.path) == filepath.Base(old)) {
			m.cursor = i
			break
		}
	}
}

func (m *downloadBrowser) leaveFolders() {
	m.choosing, m.locations, m.folderList = false, false, nil
	m.dir, m.cursor = m.previousDir, m.previousCursor
	m.rebuild()
}

// The unfiltered overview is flat. Tab drills into one root at a time.
// Search within a folder includes descendants and keeps original file paths.
func (m *downloadBrowser) rebuild() {
	m.rows = nil
	groups := map[string]int{}
	query := m.filter
	if m.editing && !m.enteringPath {
		query = m.input.Value()
	}
	terms := strings.Fields(foldForMatch(query))
	for i := range m.files {
		v := &m.files[i]
		if len(terms) > 0 && !homeListsHasAllTerms(foldForMatch(v.Path), terms) {
			continue
		}
		if m.dir != "" {
			rel, err := filepath.Rel(m.dir, v.Path)
			if err != nil || !filepath.IsLocal(rel) {
				continue
			}
			if first, _, hasFolder := strings.Cut(rel, string(filepath.Separator)); hasFolder && len(terms) == 0 {
				idx, ok := groups[first]
				if !ok {
					idx = len(m.rows)
					groups[first] = idx
					m.rows = append(m.rows, libraryRow{path: filepath.Join(m.dir, first)})
				}
				m.rows[idx].size += v.Size
				m.rows[idx].count++
				continue
			}
		}
		m.rows = append(m.rows, libraryRow{path: v.Path, size: v.Size, video: v})
	}
	slices.SortStableFunc(m.rows, func(a, b libraryRow) int {
		if (a.video == nil) != (b.video == nil) {
			if a.video == nil {
				return -1
			}
			return 1
		}
		switch m.order {
		case 1:
			return strings.Compare(strings.ToLower(filepath.Base(a.path)), strings.ToLower(filepath.Base(b.path)))
		case 2:
			return cmp.Compare(b.size, a.size)
		}
		return 0
	})
	m.cursor = max(0, min(m.cursor, len(m.rows)-1))
}
