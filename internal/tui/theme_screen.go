package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
)

// themeKey opens the THEMES screen from the home screen; ctrl+t does the same
// for keyboards where F-keys need a modifier.
const (
	themeKey      = "f3"
	themeKeyAlias = "ctrl+t"
)

func isThemeKey(key string) bool { return key == themeKey || key == themeKeyAlias }

// themeHost is what the THEMES screen needs from the rest of the program. The
// real one reads the catalog and the config folder; tests pass a fake.
type themeHost struct {
	List   func() []themes.Def
	Active func() string
	// Apply makes a theme the one in use, for this run only.
	Apply func(name string) error
	// Save remembers a theme for the next launch.
	Save func(name string) error
	// Reload reads the user's theme files again.
	Reload func()
	// Create writes a new theme file started from def and returns its name and
	// the folder it went to.
	Create func(def themes.Def, dark bool) (name, dir string, err error)
	// Problems lists theme files that could not be read.
	Problems func() []themes.Problem
}

// realThemeHost wires the screen to the process theme and the user's folder.
func realThemeHost() themeHost {
	return themeHost{
		List:   func() []themes.Def { return ThemeCatalog().All() },
		Active: ActiveThemeName,
		Apply:  SetActiveTheme,
		Save: func(name string) error {
			return ThemeCatalog().Store().SavePreference(name)
		},
		Reload:   func() { ThemeCatalog().Reload() },
		Create:   createThemeFile,
		Problems: func() []themes.Problem { return ThemeCatalog().Problems() },
	}
}

// createThemeFile writes a theme file for the user to edit, started from def.
// A built-in def becomes its "base", so the file records where it came from; a
// theme the user already wrote is copied whole. It never overwrites a file.
func createThemeFile(def themes.Def, dark bool) (name, dir string, err error) {
	catalog := ThemeCatalog()
	store := catalog.Store()
	pal, _ := def.Palette(dark)
	base := ""
	if !def.Custom {
		base = def.Name
	}
	for n := 1; n <= 99; n++ {
		name = "my-" + def.Name
		if n > 1 {
			name = fmt.Sprintf("my-%s-%d", def.Name, n)
		}
		if len(name) > themes.MaxNameLength {
			name = name[:themes.MaxNameLength]
		}
		if _, taken := catalog.Lookup(name); taken {
			continue
		}
		data := themes.NewFile(name, "", base, dark, &pal)
		path, cerr := store.Create(name, data)
		if cerr != nil {
			// A file the catalog could not read (so it is not listed) can still
			// be in the way; try the next name.
			if strings.Contains(cerr.Error(), "already exists") {
				continue
			}
			return "", "", cerr
		}
		return name, filepath.Dir(path), nil
	}
	return "", "", fmt.Errorf("could not find a free name for a copy of %s", def.Name)
}

// themePanel is the THEMES screen. It works like the theme picker of an
// editor: moving the highlight puts that theme on the whole interface at once,
// enter keeps it (and saves it), esc puts the previous one back.
type themePanel struct {
	theme *Theme
	host  themeHost

	rows     []themes.Def
	cursor   int
	offset   int
	original string // the theme in use when the screen opened

	status    string
	statusBad bool
}

func newThemePanel(theme *Theme, host themeHost) *themePanel {
	p := &themePanel{theme: theme, host: host, original: host.Active()}
	p.reload()
	for i, r := range p.rows {
		if r.Name == p.original {
			p.cursor = i
		}
	}
	return p
}

// reload re-reads the list and keeps the highlight on the same theme.
func (p *themePanel) reload() {
	keep := ""
	if p.cursor < len(p.rows) {
		keep = p.rows[p.cursor].Name
	}
	p.rows = p.host.List()
	p.cursor = max(min(p.cursor, len(p.rows)-1), 0)
	for i, r := range p.rows {
		if r.Name == keep {
			p.cursor = i
		}
	}
}

// current is the highlighted theme.
func (p *themePanel) current() (themes.Def, bool) {
	if p.cursor < 0 || p.cursor >= len(p.rows) {
		return themes.Def{}, false
	}
	return p.rows[p.cursor], true
}

// preview puts the highlighted theme on the interface. It reports whether the
// colors changed.
func (p *themePanel) preview() bool {
	def, ok := p.current()
	if !ok {
		return false
	}
	if err := p.host.Apply(def.Name); err != nil {
		p.status, p.statusBad = singleLine(err.Error()), true
		return false
	}
	p.status, p.statusBad = "", false
	return true
}

// move steps the highlight and previews the theme it lands on.
func (p *themePanel) move(delta int) bool {
	next := max(min(p.cursor+delta, len(p.rows)-1), 0)
	if next == p.cursor {
		return false
	}
	p.cursor = next
	return p.preview()
}

// jump moves the highlight to an absolute row.
func (p *themePanel) jump(to int) bool {
	return p.move(max(min(to, len(p.rows)-1), 0) - p.cursor)
}

// keep saves the highlighted theme. A failed save keeps the theme for this
// run and says why it will not be there next time.
func (p *themePanel) keep() (message string, bad bool) {
	def, ok := p.current()
	if !ok {
		return "", false
	}
	if err := p.host.Save(def.Name); err != nil {
		return fmt.Sprintf(uiText("Theme %s is on for this session. Could not save it: %s", "O tema %s vale nesta sessão. Não foi possível salvá-lo: %s"), def.Name, singleLine(err.Error())), true
	}
	return fmt.Sprintf(uiText("Theme %s saved", "Tema %s salvo"), def.Name), false
}

// newCopy writes a theme file the user can edit, from the highlighted theme.
func (p *themePanel) newCopy() bool {
	def, ok := p.current()
	if !ok {
		return false
	}
	_, dark := def.Palette(IsDark())
	name, dir, err := p.host.Create(def, dark)
	if err != nil {
		p.status, p.statusBad = uiText("Could not create the theme: ", "Não foi possível criar o tema: ")+singleLine(err.Error()), true
		return false
	}
	p.host.Reload()
	p.reload()
	for i, r := range p.rows {
		if r.Name == name {
			p.cursor = i
		}
	}
	changed := p.preview()
	p.status, p.statusBad = fmt.Sprintf(uiText("Created %s in %s. Edit the colors, then press r.", "Criado %s em %s. Edite as cores e aperte r."), name+".json", dir), false
	return changed
}

// reread loads the theme files again, so edits show without leaving.
func (p *themePanel) reread() bool {
	p.host.Reload()
	p.reload()
	changed := p.preview()
	bad := len(p.host.Problems())
	switch {
	case bad > 0 && p.status == "":
		p.status, p.statusBad = fmt.Sprintf(uiText("Reloaded. %d theme file(s) have problems: run goanime -list-themes.", "Recarregado. %d arquivo(s) de tema com problemas: rode goanime -list-themes."), bad), true
	case p.status == "":
		p.status, p.statusBad = uiText("Theme files reloaded", "Arquivos de tema recarregados"), false
	}
	return changed
}

// themeResult is what a key did to the screen.
type themeResult struct {
	closed  bool
	changed bool   // the colors changed; the host must restyle
	message string // a line for the home screen once the screen closes
	bad     bool
}

// update handles one key.
func (p *themePanel) update(msg tea.KeyPressMsg) themeResult {
	switch msg.String() {
	case "esc", "q":
		changed := false
		if p.host.Active() != p.original {
			changed = p.host.Apply(p.original) == nil
		}
		return themeResult{closed: true, changed: changed}
	case "enter":
		message, bad := p.keep()
		return themeResult{closed: true, message: message, bad: bad}
	case "up", "k":
		return themeResult{changed: p.move(-1)}
	case "down", "j":
		return themeResult{changed: p.move(1)}
	case "pgup":
		return themeResult{changed: p.move(-5)}
	case "pgdown":
		return themeResult{changed: p.move(5)}
	case "home", "g":
		return themeResult{changed: p.jump(0)}
	case "end", "G":
		return themeResult{changed: p.jump(len(p.rows) - 1)}
	case "n":
		return themeResult{changed: p.newCopy()}
	case "r":
		return themeResult{changed: p.reread()}
	}
	return themeResult{}
}

// hints is the footer while the screen is open.
func (p *themePanel) hints() []Hint {
	move := "↑↓"
	if Plain() {
		move = uiText("up/dn", "cima/baixo")
	}
	return []Hint{
		{Key: "enter", Desc: uiText("keep", "manter"), Essential: true},
		{Key: move, Desc: uiText("preview", "visualizar")},
		{Key: "n", Desc: uiText("new", "novo")},
		{Key: "r", Desc: uiText("reload", "recarregar")},
		{Key: "esc", Desc: uiText("cancel", "cancelar"), Essential: true},
	}
}

// themeChrome is the lines the screen spends outside the list: heading, help
// line, a blank, a blank, the status line.
const themeChrome = 5

// themeSampleHeight is the lines of the color sample, with its blank.
const themeSampleHeight = 3

// view draws the heading, the list of themes and a color sample, fitting the
// terminal: the list scrolls to keep the highlight in view, the sample goes
// first when the height runs short, and every line is cut to the width.
func (p *themePanel) view(width, height int) string {
	theme := p.theme
	height = max(height, 1)

	// Parts go in this order as the terminal gets shorter: the sample, the help
	// line, the gap before the status, the status, the heading. The list keeps
	// at least the highlighted row.
	avail := height - 1
	take := func(n int) bool {
		if avail < n {
			return false
		}
		avail -= n
		return true
	}
	showHeading := take(1)
	showStatus := take(1)
	showHelp := take(2)
	showGap := showStatus && take(1)
	sample := !Plain() && height >= themeChrome+themeSampleHeight+4 && take(themeSampleHeight)
	room := avail + 1 // what the other parts left, and the row kept back

	p.offset = max(min(p.offset, p.cursor), p.cursor-room+1)
	p.offset = max(min(p.offset, len(p.rows)-room), 0)

	var lines []string
	if showHeading {
		lines = append(lines, theme.Primary.Render(uiText("THEMES", "TEMAS")))
	}
	if showHelp {
		lines = append(lines,
			theme.Muted.Render(ansi.Truncate(uiText("Moving the highlight applies a theme. enter keeps it, esc goes back.", "Mover o destaque aplica o tema. Enter mantém, esc volta."), width, "…")),
			"")
	}

	nameWidth := 0
	for _, r := range p.rows {
		nameWidth = max(nameWidth, lipgloss.Width(r.Name))
	}
	end := min(p.offset+room, len(p.rows))
	for i := p.offset; i < end; i++ {
		lines = append(lines, p.row(i, nameWidth, width))
	}
	if sample {
		lines = append(lines, "")
		lines = append(lines, p.sample(width)...)
	}
	if showGap {
		lines = append(lines, "")
	}
	if showStatus {
		lines = append(lines, p.statusLine(width))
	}
	return strings.Join(lines, "\n")
}

// statusLine is what the screen says about its state: the last thing that
// happened, a note in plain mode, or where the highlight is.
func (p *themePanel) statusLine(width int) string {
	theme := p.theme
	switch {
	case p.status != "":
		style := theme.Muted
		if p.statusBad {
			style = theme.Primary
		}
		return style.Render(ansi.Truncate(p.status, width, "…"))
	case Plain():
		return theme.Muted.Render(ansi.Truncate(uiText("Plain mode has no colors: themes apply once it is off.", "O modo simples não tem cores: os temas valem fora dele."), width, "…"))
	}
	return theme.Muted.Render(fmt.Sprintf(uiText("%d of %d", "%d de %d"), p.cursor+1, len(p.rows)))
}

// row draws one theme: pointer, name, a note for the saved and custom ones,
// and the description at the right while there is room.
func (p *themePanel) row(i, nameWidth, width int) string {
	theme := p.theme
	r := p.rows[i]
	selected := i == p.cursor
	pointer := "   "
	if selected {
		pointer = drawGlyph(" ▶ ", "> ")
	}
	left := pointer + r.Name + strings.Repeat(" ", nameWidth-lipgloss.Width(r.Name))
	var notes []string
	if r.Name == p.original {
		notes = append(notes, uiText("saved", "salvo"))
	}
	if r.Custom {
		notes = append(notes, uiText("yours", "seu"))
	}
	if len(r.Warnings) > 0 {
		notes = append(notes, uiText("low contrast", "contraste baixo"))
	}
	if len(notes) > 0 {
		left += "  [" + strings.Join(notes, ", ") + "]"
	}
	line := left
	if room := width - lipgloss.Width(left) - 2; r.Description != "" && room >= 12 {
		line += "  " + ansi.Truncate(singleLine(r.Description), room, "…")
	}
	line = ansi.Truncate(line, width, "")
	switch {
	case selected:
		return theme.Selected.Render(line + strings.Repeat(" ", max(width-lipgloss.Width(line), 0)))
	default:
		return theme.Text.Render(line)
	}
}

// sample shows the colors of the theme in use side by side, so a theme can be
// judged without leaving the screen.
func (p *themePanel) sample(width int) []string {
	theme := p.theme
	first := strings.Join([]string{
		theme.Text.Render("text"), theme.Soft.Render("soft"), theme.Muted.Render("muted"),
		theme.Faint.Render("faint"), theme.Primary.Render("primary"),
	}, "  ")
	second := strings.Join([]string{
		theme.Selected.Render(" selected "), theme.Tag.Render("TAG"), theme.Keycap.Render("key"),
		theme.Notice.Render("!"), theme.Meter.Render(drawGlyph("━━━", "###")) + theme.MeterEmpty.Render(drawGlyph("━━", "--")),
	}, "  ")
	return []string{ansi.Truncate(first, width, ""), ansi.Truncate(second, width, "")}
}
