package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The home screen of the Evangelion themes: a command center instead of a
// list. A title card, the console on the left (target designation, the sortie
// log, the archive and the history) and the status board on the right (the
// battery countdown of the highlighted episode or the Tokyo-3 clock, the three
// MAGI and the synchro graph). It draws the same rows the standard home does,
// so every key works as it did.

const (
	// The console needs this much; smaller terminals get the standard home.
	nervConsoleMinWidth  = 60
	nervConsoleMinHeight = 18
	// The status board needs a second column.
	nervBoardMinWidth = 98
	nervBoardWidth    = 42
	// The title card needs this many rows.
	nervHeroMinHeight = 28
)

// nervMotto is the line under the agency's name: Robert Browning, 1841.
const nervMotto = "God's in his heaven. All's right with the world."

// commandHome reports whether the home screen is drawn as the command center.
// The favorites tab keeps the standard list, which pages and nests.
func (m *searchHomeModel) commandHome(width, height int) bool {
	return m.theme.NERV && !m.onFavorites() && width >= nervConsoleMinWidth && height >= nervConsoleMinHeight
}

// commandColumns splits the width between the console and the status board;
// board is 0 when there is no room for one.
func commandColumns(width int) (console, board int) {
	if width < nervBoardMinWidth {
		return width, 0
	}
	return width - nervBoardWidth - 2, nervBoardWidth
}

// bigLetters is the title card's type, three rows tall.
var bigLetters = map[rune][3]string{
	'G': {"█▀▀▀", "█ ▀█", "▀▀▀▀"},
	'O': {"█▀▀█", "█  █", "▀▀▀▀"},
	'A': {"▄▀▀▄", "█▀▀█", "▀  ▀"},
	'N': {"█▄ █", "█ ▀█", "▀  ▀"},
	'I': {"▀█▀", " █ ", "▀▀▀"},
	'M': {"█▄ ▄█", "█ ▀ █", "▀   ▀"},
	'E': {"█▀▀▀", "█▀▀ ", "▀▀▀▀"},
}

func bigWord(word string) [3]string {
	var out [3]string
	for _, r := range word {
		for i, part := range bigLetters[r] {
			out[i] += part + " "
		}
	}
	return out
}

// nervHero is the title card: the name in block letters, the agency beside it
// and a band of warning stripes below. It is nervHeroRows tall.
const nervHeroRows = 4

func nervHero(theme *Theme, width, frame int) []string {
	title := bigWord("GOANIME")
	side := []string{uiText("SPECIAL AGENCY NERV", "AGÊNCIA ESPECIAL NERV"), uiText("TOKYO-3 // CENTRAL DOGMA", "TÓQUIO-3 // DOGMA CENTRAL"), nervMotto}
	if ShowJapanese() {
		side[0] = nervGloss + "ネルフ  " + side[0]
	}
	styles := []lipgloss.Style{theme.Primary, theme.Gloss, theme.Muted}
	out := make([]string, 0, nervHeroRows)
	for i := range 3 {
		line := theme.Primary.Render(title[i])
		if room := width - lipgloss.Width(line) - 3; room >= 20 {
			line += "   " + styles[i].Render(ansi.Truncate(side[i], room, "…"))
		}
		out = append(out, ansi.Truncate(line, width, ""))
	}
	return append(out, hazardRun(&theme.Primary, &theme.Border, width, frame, 1))
}

// nervSectionBox frames body under a title, width cells wide.
func nervSectionBox(theme *Theme, title, gloss, body string, width int) []string {
	b := frame()
	inner := width - 4
	out := []string{nervTitleRule(theme, &theme.Border, b.tl, b.tr, title, gloss, width)}
	for line := range strings.SplitSeq(body, "\n") {
		line = ansi.Truncate(line, inner, "")
		out = append(out, theme.Border.Render(b.v)+" "+line+strings.Repeat(" ", max(inner-lipgloss.Width(line), 0))+" "+theme.Border.Render(b.v))
	}
	return append(out, theme.Border.Render(b.bl+strings.Repeat(b.h, max(width-2, 0))+b.br))
}

// nervHomeView lays out the command center in width by height cells.
func (m *searchHomeModel) nervHomeView(width, height int) string {
	var top []string
	if height >= nervHeroMinHeight {
		top = nervHero(&m.theme, width, frameNo())
	}
	bodyHeight := height - len(top)
	console, board := commandColumns(width)
	left := m.nervConsole(console, bodyHeight, board == 0)
	if board == 0 {
		return strings.Join(append(top, left...), "\n")
	}
	right := m.nervBoard(board, bodyHeight)
	column := lipgloss.NewStyle().Width(console + 2)
	body := lipgloss.JoinHorizontal(lipgloss.Top,
		column.Render(fitBlock(strings.Join(left, "\n"), console, bodyHeight)), strings.Join(right, "\n"))
	if len(top) == 0 {
		return body
	}
	return strings.Join(top, "\n") + "\n" + body
}

// nervConsole is the left column, scrolled to keep the focused line in sight.
// alone says there is no status board, so the highlighted episode's time left
// is told here.
func (m *searchHomeModel) nervConsole(width, height int, alone bool) []string {
	var lines []string
	focusLine := 0
	add := func(block []string, selected int) {
		if selected >= 0 {
			focusLine = len(lines) + selected
		}
		lines = append(lines, block...)
	}
	split := func(s string) []string { return strings.Split(s, "\n") }

	add(split(m.searchBox(width)), 1)
	if drop := m.suggestionsView(width); drop != "" {
		add(split(drop), m.sugCursor)
	}
	add(split(ansi.Truncate(m.scopeTabs(), width, "")), -1)
	noticeStart := len(lines)
	var notice []string
	if question := m.questionView(width); question != "" {
		add(split(question), 0)
		notice = lines[noticeStart:]
	}

	section := func(kind homeRowKind, title, gloss, body string) {
		line := m.sectionCursor(kind)
		if line >= 0 {
			line++ // the frame's top rule
		}
		add(nervSectionBox(&m.theme, title, gloss, body, width), line)
	}
	inner := width - 4
	if len(m.continueAll) > 0 {
		body := renderHomeRows(&m.theme, m.continueItems(), m.sectionCursor(homeRowContinue), inner)
		if row, ok := m.currentRowForPanel(); ok && alone {
			if e := m.continueAll[row.index]; e.Duration > 0 {
				left := FormatClock(float64(max(e.Duration-e.Position, 0)))
				body += "\n" + m.theme.Notice.Render("!") + " " + m.theme.Primary.Render(left) +
					m.theme.Muted.Render("  "+uiText("TIME REMAINING", "TEMPO RESTANTE"))
			}
		}
		section(homeRowContinue, uiText("CONTINUE · SORTIE LOG", "CONTINUAR · SURTIDAS"), "出撃記録", body)
	}
	section(homeRowFavorite, uiText("FAVORITES · ARCHIVE", "FAVORITOS · ARQUIVO"), "保管庫", m.favoritesView(inner))
	if recent := m.recentView(inner); recent != "" {
		section(homeRowRecent, uiText("RECENT · HISTORY", "RECENTES · HISTÓRICO"), "履歴", recent)
	}
	// Spare rows go to SEELE and the synchro graph; they never push a row of
	// the lists off the screen.
	if !alone {
		if plates := seelePlates(&m.theme, width, frameNo()); len(lines)+len(plates)+1 <= height {
			lines = append(append(lines, ""), plates...)
		}
		if rows := min(height-len(lines)-2, 3); rows > 0 {
			wave := nervWave(&m.theme.Meter, width-4, rows, frameNo())
			lines = append(lines, nervSectionBox(&m.theme, uiText("SYNC GRAPH", "GRÁFICO DE SINCRONIA"), "同調波形", strings.Join(wave, "\n"), width)...)
		}
	}
	return visibleHomeLines(lines, focusLine, height, noticeStart, notice)
}

// nervBoard is the right column: as many of its instruments as fit, the
// countdown first.
func (m *searchHomeModel) nervBoard(width, height int) []string {
	const magiRows = 10
	room := height
	if room >= 14+magiRows {
		room -= magiRows // keep the MAGI on screen beside the countdown
	}
	var out []string
	if row, ok := m.currentRowForPanel(); ok {
		if panel := fitPanel(&m.theme, m.continuePanel(&m.continueAll[row.index]), width, room); panel != "" {
			out = strings.Split(panel, "\n")
		}
	}
	if out == nil {
		out = nervClockPanel(&m.theme, m.now(), width, frameNo())
	}
	triad := magiTriad(&m.theme, [3]magiStat{
		{uiText("HISTORY", "HISTÓRICO"), len(m.recentAll)},
		{uiText("ARCHIVE", "ARQUIVO"), len(m.favoriteAll)},
		{uiText("SORTIES", "SURTIDAS"), len(m.continueAll)},
	}, width, frameNo())
	if len(out)+len(triad) <= height {
		out = append(out, triad...)
	}
	if len(out) > height {
		out = out[:max(height, 0)]
	}
	return out
}

// nervClockPanel is the board's standby instrument: the time in Tokyo-3, which
// is wherever the user is.
func nervClockPanel(theme *Theme, now time.Time, width, frame int) []string {
	clock := now.Format("15:04")
	if frame%8 >= 4 {
		clock = strings.ReplaceAll(clock, ":", ";")
	}
	var body []string
	for _, row := range bigClock(clock) {
		body = append(body, strings.Repeat(" ", max((width-4-lipgloss.Width(row))/2, 0))+theme.Primary.Render(row))
	}
	body = append(body, theme.Muted.Render(uiText("STANDBY · TOKYO-3 LOCAL TIME", "AGUARDANDO · HORA DE TÓQUIO-3")))
	return nervSectionBox(theme, uiText("STANDBY", "PRONTIDÃO"), "待機中", strings.Join(body, "\n"), width)
}

// magiStat is what one MAGI computer watches over.
type magiStat struct {
	name  string
	count int
}

// magiTriad draws the three computers as the series lays them out: BALTHASAR
// above, CASPER and MELCHIOR below, joined to the middle. stats are
// MELCHIOR's, BALTHASAR's and CASPER's. One of them is lit in turn.
func magiTriad(theme *Theme, stats [3]magiStat, width, frame int) []string {
	const box = 17
	inner := width - 4
	lit := -1
	if frame > 0 {
		lit = (frame / 6) % 3
	}
	computer := func(i int) []string {
		style := theme.Muted
		if i == lit {
			style = theme.Primary
		}
		cell := func(text string, s lipgloss.Style) string {
			text = ansi.Truncate(text, box-2, "")
			pad := box - 2 - lipgloss.Width(text)
			return style.Render("│") + strings.Repeat(" ", pad/2) + s.Render(text) + strings.Repeat(" ", pad-pad/2) + style.Render("│")
		}
		return []string{
			style.Render("┌" + strings.Repeat("─", box-2) + "┐"),
			cell(magiNames[i], style),
			cell(fmt.Sprintf("%s %d", stats[i].name, stats[i].count), theme.Text),
			style.Render("└" + strings.Repeat("─", box-2) + "┘"),
		}
	}
	center := func(s string) string {
		return strings.Repeat(" ", max((inner-lipgloss.Width(s))/2, 0)) + s
	}
	var body []string
	for _, line := range computer(1) {
		body = append(body, center(line))
	}
	body = append(body, center(theme.Border.Render(drawGlyph("╱", "/"))+"      "+theme.Primary.Render("MAGI")+"      "+theme.Border.Render(drawGlyph("╲", "\\"))))
	casper, melchior := computer(2), computer(0)
	for i := range casper {
		gap := "  "
		if i == 1 {
			gap = theme.Border.Render("──")
		}
		body = append(body, center(casper[i]+gap+melchior[i]))
	}
	return nervSectionBox(theme, "MAGI SYSTEM", magiPendingGloss, strings.Join(body, "\n"), width)
}
