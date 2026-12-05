package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/alvarorichard/Goanime/v2/internal/favorites"
	"github.com/charmbracelet/x/ansi"
)

// newFavoriteLists opens the saved lists the result screen offers on ctrl+l.
// When it returns nil the whole feature is absent: no key, no hint, no tip. A
// variable so tests install fakes and the app installs the real store.
var newFavoriteLists = func() FavoriteLists { return StoreLists(favorites.Default()) }

const (
	// pickerMaxNameRunes is how long a list's name can be typed.
	pickerMaxNameRunes = 40
	// pickerMaxLists is how many lists of their own a user can have.
	pickerMaxLists = 50
	// pickerStatusLines is the room the status line has under the rows: a
	// sentence wraps to this many lines before it is cut.
	pickerStatusLines = 2
	// pickerWrapSlack is the cells a wrapped line may lose to a word break.
	pickerWrapSlack = 8
	// pickerNamePlaceholder shows what a name could look like.
	pickerNamePlaceholder = "e.g. Weekend marathon"
)

// pickerState is the "Add to a list" overlay of the result screen: the
// lists to put the highlighted work in, and the entry that names a new one.
//
// It reads the lists once when it opens and keeps its copy in step with every
// change it makes, so drawing it never touches the saved file.
type pickerState struct {
	theme *Theme
	lists FavoriteLists
	work  HomeFavorite
	// title is the work as the screen names it, for the heading and the status.
	title string

	items   []HomeList
	member  map[string]bool // list ID -> the work is in it
	loadErr error           // Lists() failed: there is nothing to pick from
	// favKeys is the result screen's set of FAVORITES keys, kept in step when
	// the Favorites list changes so the row's star follows.
	favKeys map[string]bool

	cursor int // 0 is "+ Create a new list", then one row per list
	offset int // the first row drawn
	room   int // how many rows fit; 0 until the screen has been measured

	status pickerStatus

	naming  bool
	input   textinput.Model
	nameErr string
	// created remembers a list that was made but could not take the work, so
	// pressing enter again adds the work to it instead of making a second one.
	createdID, createdName string
}

// pickerStatus is the sentence under the rows. The work's title sits between
// prefix and suffix so a long title is what gets shortened.
type pickerStatus struct {
	prefix, work, suffix string
	failed               bool
}

func (s pickerStatus) text(titleRoom int) string {
	if s.work == "" || titleRoom <= 0 {
		return s.prefix + s.work + s.suffix
	}
	return s.prefix + ansi.Truncate(s.work, titleRoom, "…") + s.suffix
}

// newPickerState opens the picker for work, named title on screen. It reads
// the lists and the work's membership once.
func newPickerState(theme *Theme, lists FavoriteLists, work HomeFavorite, title string, favKeys map[string]bool) *pickerState {
	p := &pickerState{
		theme:   theme,
		lists:   lists,
		work:    work,
		title:   title,
		member:  map[string]bool{},
		favKeys: favKeys,
		input:   newPickerNameInput(theme),
	}
	p.items, p.loadErr = lists.Lists()
	if p.loadErr != nil {
		p.items = nil
		return p
	}
	for id, in := range lists.Membership(work.Key) {
		if in {
			p.member[id] = true
		}
	}
	return p
}

// newPickerNameInput is the text entry that names a new list.
func newPickerNameInput(theme *Theme) textinput.Model {
	input := textinput.New()
	input.Prompt = drawGlyph("❯ ", "> ")
	input.Placeholder = uiText(pickerNamePlaceholder, "Ex.: Maratona de fim de semana")
	input.CharLimit = pickerMaxNameRunes
	styles := textinput.DefaultStyles(themeIsDark())
	styles.Focused.Text = theme.Text
	styles.Focused.Placeholder = theme.Muted
	styles.Focused.Prompt = theme.Primary
	styles.Blurred = styles.Focused
	styles.Cursor.Color = theme.Primary.GetForeground()
	styles.Cursor.Shape = tea.CursorBlock
	input.SetStyles(styles)
	return input
}

// rowCount is how many rows the picker offers: the create row and the lists.
func (p *pickerState) rowCount() int {
	if p.loadErr != nil {
		return 0
	}
	return 1 + len(p.items)
}

// pickerLayout is how the picker's height is shared out.
type pickerLayout struct {
	title       bool
	spacers     bool // a line above and below the rows, for the "more" notes
	statusLines int
	rows        int
}

// pickerLayoutFor shares height lines between the heading, the rows and the status:
// the rows shrink last, the spacers go first.
func pickerLayoutFor(height int) pickerLayout {
	switch {
	case height >= 9:
		return pickerLayout{title: true, spacers: true, statusLines: pickerStatusLines, rows: height - 3 - pickerStatusLines}
	case height >= 5:
		return pickerLayout{title: true, statusLines: pickerStatusLines, rows: height - 1 - pickerStatusLines}
	case height >= 3:
		return pickerLayout{title: true, statusLines: 1, rows: height - 2}
	case height == 2:
		return pickerLayout{title: true, rows: 1}
	}
	return pickerLayout{rows: 1}
}

// pickerWindowStart is the first row drawn so the cursor row is on screen, moving
// the window as little as possible.
func pickerWindowStart(offset, cursor, total, rows int) int {
	rows = max(rows, 1)
	if cursor < offset {
		offset = cursor
	}
	if cursor >= offset+rows {
		offset = cursor - rows + 1
	}
	return max(min(offset, total-rows), 0)
}

// fit measures the picker for a body width by height and keeps the cursor row
// on screen. It is called when the picker opens and on every resize.
func (p *pickerState) fit(width, height int) {
	p.room = pickerLayoutFor(height).rows
	p.offset = pickerWindowStart(p.offset, p.cursor, p.rowCount(), p.room)
	// The width is in cells: 40 wide characters can fill 80 of them.
	p.input.SetWidth(max(width-lipgloss.Width(p.input.Prompt)-pickerIndent-1, 8))
}

// handleKey acts on a key press and reports whether the picker should close.
func (p *pickerState) handleKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if p.naming {
		return p.nameKey(msg), false
	}
	switch msg.String() {
	case "esc", "q":
		return nil, true
	case "enter":
		return p.choose(), false
	case "up":
		p.move(-1)
	case "down":
		p.move(1)
	case "pgup":
		p.move(-max(p.room-1, 1))
	case "pgdown":
		p.move(max(p.room-1, 1))
	case "home":
		p.move(-p.rowCount())
	case "end":
		p.move(p.rowCount())
	}
	return nil, false
}

// move shifts the cursor by delta rows, stopping at the first and last.
func (p *pickerState) move(delta int) {
	if p.rowCount() == 0 {
		return
	}
	p.cursor = max(min(p.cursor+delta, p.rowCount()-1), 0)
	p.offset = pickerWindowStart(p.offset, p.cursor, p.rowCount(), p.room)
}

// choose is enter on the highlighted row.
func (p *pickerState) choose() tea.Cmd {
	if p.rowCount() == 0 {
		return nil
	}
	if p.cursor == 0 && p.atLimit() {
		p.status = pickerStatus{prefix: p.limitSentence(), failed: true}
		return nil
	}
	if p.cursor == 0 {
		return p.startNaming()
	}
	p.toggle(p.cursor - 1)
	return nil
}

// toggle puts the work in the list at index, or takes it off, and says so.
func (p *pickerState) toggle(index int) {
	list := p.items[index]
	on, err := p.lists.ToggleWork(list.ID, p.work)
	if err != nil {
		p.status = pickerStatus{prefix: fmt.Sprintf(uiText("Could not change %s. %s", "Não foi possível alterar %s. %s"), pickerQuoted(homeListName(list)), friendly(err)), failed: true}
		return
	}
	p.applyToggle(index, on)
	if on {
		p.status = pickerStatus{prefix: uiText(`Added "`, `Adicionado "`), work: p.title, suffix: uiText(`" to `, `" em `) + singleLine(homeListName(list)) + "."}
		return
	}
	p.status = pickerStatus{prefix: uiText(`Removed "`, `Removido "`), work: p.title, suffix: uiText(`" from `, `" de `) + singleLine(homeListName(list)) + "."}
}

// applyToggle records that the work is now in the list at index (or not): the
// membership, the list's count and, for Favorites, the result row's star.
func (p *pickerState) applyToggle(index int, on bool) {
	list := &p.items[index]
	was := p.member[list.ID]
	switch {
	case on && !was:
		list.Count++
	case !on && was:
		list.Count = max(list.Count-1, 0)
	}
	if on {
		p.member[list.ID] = true
	} else {
		delete(p.member, list.ID)
	}
	if list.ID != FavoritesListID || p.favKeys == nil {
		return
	}
	if on {
		p.favKeys[p.work.Key] = true
	} else {
		delete(p.favKeys, p.work.Key)
	}
}

// userLists is how many lists the user made: Favorites is not counted.
func (p *pickerState) userLists() int {
	n := 0
	for i := range p.items {
		if !p.items[i].Auto && p.items[i].ID != FavoritesListID {
			n++
		}
	}
	return n
}

// atLimit reports whether no more lists can be made.
func (p *pickerState) atLimit() bool {
	return p.userLists() >= pickerMaxLists
}

// limitSentence says, before a name is typed, that the lists are full.
func (p *pickerState) limitSentence() string {
	return fmt.Sprintf(uiText("You have %d lists, the most there can be. Delete one first.", "Você atingiu o limite de %d listas. Exclua uma lista primeiro."), p.userLists())
}

// startNaming opens the name entry.
func (p *pickerState) startNaming() tea.Cmd {
	p.naming = true
	p.status = pickerStatus{}
	return p.input.Focus()
}

// nameKey handles a key press in the name entry.
func (p *pickerState) nameKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		p.stopNaming()
		return nil
	case "enter":
		p.submitName()
		return nil
	}
	return p.forward(msg)
}

// forward hands a message that is not a key press (a pasted text, the
// cursor's blink) to the name entry.
func (p *pickerState) forward(msg tea.Msg) tea.Cmd {
	before := p.input.Value()
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	if p.input.Value() != before {
		p.nameErr = ""
	}
	return cmd
}

// stopNaming goes back to the lists, creating nothing more. The entry is left
// empty for the next time.
func (p *pickerState) stopNaming() {
	p.naming = false
	p.nameErr = ""
	p.createdID, p.createdName = "", ""
	p.input.Reset()
	p.input.Blur()
}

// submitName makes the list and puts the work in it. A failure stays in the
// name entry, with the name as typed.
func (p *pickerState) submitName() {
	name := p.input.Value()
	index := p.indexOf(p.createdID)
	if p.createdID == "" || name != p.createdName || index < 0 {
		list, err := p.lists.Create(name)
		if err != nil {
			p.nameErr = friendly(err)
			return
		}
		p.items = append(p.items, list)
		index = len(p.items) - 1
		p.createdID, p.createdName = list.ID, name
	}
	list := p.items[index]
	on, err := p.lists.ToggleWork(list.ID, p.work)
	if err != nil {
		p.nameErr = fmt.Sprintf(uiText("Made the list %s, but could not add %s. %s", "A lista %s foi criada. Não foi possível adicionar %s. %s"), pickerQuoted(homeListName(list)), pickerQuoted(p.title), friendly(err))
		return
	}
	p.applyToggle(index, on)
	p.stopNaming()
	p.cursor = 1 + index
	p.offset = pickerWindowStart(p.offset, p.cursor, p.rowCount(), p.room)
	if !on {
		p.status = pickerStatus{prefix: uiText("Created ", "Lista criada: ") + pickerQuoted(homeListName(list)) + ".", suffix: ""}
		return
	}
	p.status = pickerStatus{prefix: uiText("Created ", "Lista criada: ") + pickerQuoted(homeListName(list)) + uiText(` and added "`, `. Adicionado "`), work: p.title, suffix: `".`}
}

// indexOf is the position of the list with id in items, or -1.
func (p *pickerState) indexOf(id string) int {
	for i := range p.items {
		if id != "" && p.items[i].ID == id {
			return i
		}
	}
	return -1
}

// quoted is a name between quotes, on one line.
func pickerQuoted(name string) string {
	return `"` + singleLine(name) + `"`
}

// hints are the footer's keys while the picker is open.
func (p *pickerState) hints() []Hint {
	if p.naming {
		return []Hint{
			{Key: "enter", Desc: uiText("create", "criar"), Essential: true},
			{Key: "esc", Desc: uiText("back", "voltar"), Essential: true},
		}
	}
	if p.rowCount() == 0 {
		return []Hint{{Key: "esc", Desc: uiText("close", "fechar"), Essential: true}}
	}
	move := drawGlyph("↑↓", uiText("up/dn", "cima/baixo"))
	return []Hint{
		{Key: "enter", Desc: p.enterWord(), Essential: true},
		{Key: move, Desc: uiText("move", "mover")},
		{Key: "esc", Desc: uiText("when you are done", "concluir"), Essential: true},
	}
}

// enterWord is what enter will do on the highlighted row.
func (p *pickerState) enterWord() string {
	switch {
	case p.cursor == 0 && p.atLimit():
		return uiText("see why", "ver motivo")
	case p.cursor == 0:
		return uiText("new list", "nova lista")
	case p.member[p.items[p.cursor-1].ID]:
		return uiText("take off", "remover")
	}
	return uiText("add", "adicionar")
}

// view draws the picker in a width by height body.
func (p *pickerState) view(width, height int) string {
	if p.naming {
		return p.nameView(width, height)
	}
	layout := pickerLayoutFor(height)
	var lines []string
	if layout.title {
		lines = append(lines, p.heading(width))
	}
	if p.loadErr != nil {
		text := uiText("Could not read your lists. ", "Não foi possível ler suas listas. ") + friendly(p.loadErr)
		notice := strings.TrimRight(renderNotice(p.theme, text, width-pickerIndent), "\n")
		lines = append(lines, "", pickerIndented(strings.ReplaceAll(notice, "\n", "\n"+pickerIndented(""))), "", pickerIndented(p.theme.Muted.Render(uiText("esc closes this.", "Esc fecha esta tela."))))
		return strings.Join(lines, "\n")
	}
	start := pickerWindowStart(p.offset, p.cursor, p.rowCount(), layout.rows)
	end := min(start+layout.rows, p.rowCount())
	if layout.spacers {
		lines = append(lines, p.more(start > 0, pickerAboveNote(start), width))
	}
	for i := start; i < end; i++ {
		lines = append(lines, p.renderRow(i, width))
	}
	if layout.spacers {
		lines = append(lines, p.more(end < p.rowCount(), pickerBelowNote(p.rowCount()-end), width))
	}
	lines = append(lines, p.statusLines(width, layout.statusLines)...)
	return strings.Join(lines, "\n")
}

func pickerAboveNote(n int) string {
	return drawGlyph("↑ ", "^ ") + fmt.Sprintf(uiText("%d more above", "%d acima"), n)
}
func pickerBelowNote(n int) string {
	return drawGlyph("↓ ", "v ") + fmt.Sprintf(uiText("%d more below", "%d abaixo"), n)
}

// more is the line above or below the rows: a note when rows are out of sight
// that way, empty otherwise.
func (p *pickerState) more(show bool, note string, width int) string {
	if !show {
		return ""
	}
	return p.theme.Muted.Render(ansi.Truncate("   "+note, width, "…"))
}

// heading is the first line: what is being put in a list.
func (p *pickerState) heading(width int) string {
	lead, tail := uiText(`Add "`, `Adicionar "`), uiText(`" to a list`, `" a uma lista`)
	room := width - pickerIndent - lipgloss.Width(lead) - lipgloss.Width(tail)
	title := singleLine(p.title)
	text := lead + title + tail
	if room >= 1 {
		text = lead + ansi.Truncate(title, room, "…") + tail
	}
	return pickerIndented(p.theme.Text.Bold(true).Render(ansi.Truncate(text, width-pickerIndent, "…")))
}

// pickerIndent is the margin the picker's sentences keep, like the result
// list's.
const pickerIndent = 1

// indented puts the margin before a line.
func pickerIndented(line string) string {
	return strings.Repeat(" ", pickerIndent) + line
}

// statusLines is the sentence about what just happened, wrapped to at most
// lines lines.
func (p *pickerState) statusLines(width, lines int) []string {
	if lines == 0 {
		return nil
	}
	if p.status.prefix == "" && p.status.work == "" {
		return p.idleLines(width, lines)
	}
	// Room for the work's title: what the sentence leaves of the lines, less
	// some slack for the words that wrap.
	room := width*lines - lipgloss.Width(p.status.prefix) - lipgloss.Width(p.status.suffix) - lines*pickerWrapSlack
	text := p.status.text(max(room, minTitleWidth))
	var out []string
	width = max(width-pickerIndent, 1)
	if p.status.failed {
		out = strings.Split(strings.TrimRight(renderNotice(p.theme, text, width), "\n"), "\n")
	} else {
		wrapped := strings.Split(ansi.Wrap(text, width, ""), "\n")
		if len(wrapped) > lines {
			wrapped = append(wrapped[:lines-1], ansi.Truncate(strings.Join(wrapped[lines-1:], " "), width, "…"))
		}
		for _, line := range wrapped {
			out = append(out, p.theme.Primary.Render(line))
		}
	}
	for i := range out {
		out[i] = pickerIndented(out[i])
	}
	if len(out) > lines {
		out = out[:lines]
	}
	return out
}

// idleLines is what the status area says before anything was done: how to use
// the picker and how to finish, or that no more lists can be made.
func (p *pickerState) idleLines(width, lines int) []string {
	text := uiText("enter adds it or takes it off. esc when you are done.", "Enter adiciona ou remove o título. Esc fecha esta tela.")
	if p.atLimit() {
		text = p.limitSentence()
	}
	out := make([]string, lines)
	wrapped := strings.Split(ansi.Wrap(text, max(width-pickerIndent, 1), ""), "\n")
	for i := 0; i < len(wrapped) && i < lines; i++ {
		out[i] = pickerIndented(p.theme.Muted.Render(wrapped[i]))
	}
	return out
}

// pickerRow is what one row says.
type pickerRow struct {
	create bool
	star   bool
	name   string
	count  string
	in     bool
}

// rowFor describes row i of the picker.
func (p *pickerState) rowFor(i int) pickerRow {
	if i == 0 {
		name := uiText("Create a new list", "Criar lista")
		if p.atLimit() {
			name += fmt.Sprintf(uiText(" (you have %d, the most there can be)", " (limite de %d listas atingido)"), p.userLists())
		}
		return pickerRow{create: true, name: name}
	}
	list := p.items[i-1]
	return pickerRow{
		star:  list.ID == FavoritesListID,
		name:  homeListName(list),
		count: pickerCountLabel(list.Count),
		in:    p.member[list.ID],
	}
}

// pickerCountLabel is "12 titles", "1 title" or "empty": the word the results
// screen uses.
func pickerCountLabel(n int) string {
	switch {
	case n <= 0:
		return uiText("empty", "vazia")
	case n == 1:
		return uiText("1 title", "1 título")
	}
	return fmt.Sprintf(uiText("%d titles", "%d títulos"), n)
}

func (p *pickerState) renderRow(i, width int) string {
	return renderPickerRow(p.theme, p.rowFor(i), i == p.cursor, width)
}

// renderPickerRow draws one row like the home screen's rows: the cursor, the
// name, then the count and whether the work is in the list at the right. That
// it is in the list is said in words (and "[x]" in plain mode), never by
// colour alone.
func renderPickerRow(theme *Theme, r pickerRow, selected bool, width int) string {
	body, side, mark := theme.Text, theme.Muted, theme.Primary
	if selected {
		body, side, mark = theme.Selected, theme.SelectedMuted, theme.Selected
	}
	cursor := drawGlyph(" ▶ ", " > ")
	if !selected {
		cursor = "   "
	}
	left := cursor
	switch {
	case r.create:
		left += mark.Render("+") + body.Render(" "+r.name)
	default:
		if Plain() {
			box := "[ ] "
			if r.in {
				box = "[x] "
			}
			left += body.Render(box)
		}
		star := "  "
		if r.star {
			star = drawGlyph("★ ", "* ")
		}
		left += mark.Render(star) + body.Render(r.name)
	}
	fill := func(n int) string {
		if selected {
			return theme.Selected.UnsetBold().Render(strings.Repeat(" ", max(n, 0)))
		}
		return strings.Repeat(" ", max(n, 0))
	}
	right := pickerRowSide(&side, &mark, r, width-lipgloss.Width(cursor)-minTitleWidth-1)
	if room := width - lipgloss.Width(left) - lipgloss.Width(right) - 1; room < 1 {
		left = ansi.Truncate(left, max(width-lipgloss.Width(right)-1, 1), "…")
	}
	line := left + fill(width-lipgloss.Width(left)-lipgloss.Width(right)) + right
	if selected {
		line += fill(width - lipgloss.Width(line))
	}
	return ansi.Truncate(line, width, "")
}

// pickerRowSide is the right part of a row: the count and the membership
// note ("in this list"; in plain mode also "not in this list"), the note cut
// to a bare tick (or nothing in plain mode, where the brackets already say it)
// when the row is narrow.
func pickerRowSide(side, mark *lipgloss.Style, r pickerRow, room int) string {
	if r.create {
		return ""
	}
	full := side.Render(r.count)
	note := ""
	switch {
	case r.in:
		note = drawGlyph(uiText("✓ in this list", "✓ nesta lista"), uiText("in this list", "nesta lista"))
	case Plain():
		// Words, not only "[ ]": a screen reader says what the brackets mean.
		note = uiText("not in this list", "fora desta lista")
	}
	if note != "" && lipgloss.Width(full)+3+lipgloss.Width(note) > room {
		note = ""
		if r.in {
			note = drawGlyph("✓", "")
		}
	}
	if note != "" {
		full += side.Render("   ") + mark.Render(note)
	}
	return full
}

// counter is how much of the name's room is used: "12/40", in words at the
// end, where typing stops.
func (p *pickerState) counter() string {
	n := utf8.RuneCountInString(p.input.Value())
	if n >= pickerMaxNameRunes {
		return fmt.Sprintf(uiText("%d/%d, the most a name can have", "%d/%d, limite do nome"), pickerMaxNameRunes, pickerMaxNameRunes)
	}
	return fmt.Sprintf("%d/%d", n, pickerMaxNameRunes)
}

// nameView draws the name entry.
func (p *pickerState) nameView(width, height int) string {
	lines := []string{
		p.theme.Text.Bold(true).Render(uiText("Name your list", "Nome da lista")),
		p.theme.Muted.Render(ansi.Truncate(uiText("It will start with ", "A lista começa com ")+pickerQuoted(p.title)+uiText(" in it.", "."), width-pickerIndent, "…")),
	}
	roomy := height >= 7
	if roomy {
		lines = append(lines, "")
	}
	lines = append(lines, p.input.View())
	if p.nameErr != "" {
		lines = append(lines, strings.TrimRight(renderNotice(p.theme, p.nameErr, width-pickerIndent), "\n"))
	} else {
		lines = append(lines, p.theme.Muted.Render(p.counter()))
	}
	if roomy {
		lines = append(lines, "")
	}
	lines = append(lines, p.theme.Muted.Render(uiText("enter create ", "Enter cria ")+drawGlyph("·", "-")+uiText(" esc back", " Esc volta")))
	for i := range lines {
		lines[i] = ansi.Truncate(pickerIndented(lines[i]), width, "")
	}
	return strings.Join(lines, "\n")
}

// openPicker opens the "Add to a list" overlay for the highlighted work. It
// reports false when there is nothing to open it for.
func (m *animeResultsModel) openPicker() bool {
	item, ok := m.results.SelectedItem().(animeGroupItem)
	if !ok || item.group == nil || m.lists == nil {
		return false
	}
	entry := m.favoriteEntry(item)
	work := HomeFavorite{Key: entry.Key, Title: entry.Title, Year: entry.Year, Media: entry.Media, Source: entry.Source}
	m.picker = newPickerState(&m.theme, m.lists, work, item.Title(), m.favKeys)
	m.fitPicker()
	return true
}

// fitPicker re-measures the open picker for the screen's size.
func (m *animeResultsModel) fitPicker() {
	if m.picker == nil {
		return
	}
	width, height := m.shell.ContentSize()
	m.picker.fit(width, max(height-m.noticeHeight(width), 1))
}

// updatePicker routes a key press to the open picker. ctrl+c quits like it
// does everywhere on the screen.
func (m *animeResultsModel) updatePicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		m.err = ErrSelectionCancelled
		return m, tea.Quit
	}
	cmd, closed := m.picker.handleKey(msg)
	if closed {
		m.picker = nil
	}
	// The picker may have starred or unstarred the work in FAVORITES.
	m.reservePlainPanel()
	return m, cmd
}
