package tui

import (
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The home screen of the Evangelion themes. It is quiet: a title card, the
// console on the left (the search, then what to continue, the favorites and
// the recent ones) and, where there is room, one instrument on the right, the
// time left of the highlighted episode or the clock. It draws the same rows
// the standard home does, so every key works as it did.

const (
	// The console needs this much; smaller terminals get the standard home.
	nervConsoleMinWidth  = 60
	nervConsoleMinHeight = 18
	// The status board needs a second column.
	nervBoardMinWidth = 92
	nervBoardWidth    = 42
	// The title card needs this many rows.
	nervHeroMinHeight = 24
)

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

// nervHero is the title card: the name, spaced out, and room around it. It
// is three rows tall.
func nervHero(theme *Theme, width int) []string {
	return []string{"", ansi.Truncate(theme.Primary.Render("G O A N I M E"), width, ""), ""}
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
		top = nervHero(&m.theme, width)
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

	section := func(kind homeRowKind, title, body string) {
		line := m.sectionCursor(kind)
		if line >= 0 {
			line++ // the heading
		}
		// A list is a heading and its rows; only the search and the board are
		// framed, and a blank line is the space between lists.
		block := append([]string{nervSection(&m.theme, title)}, strings.Split(body, "\n")...)
		block = append([]string{""}, block...)
		if line >= 0 {
			line++
		}
		add(block, line)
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
		section(homeRowContinue, uiText("CONTINUE", "CONTINUAR"), body)
	}
	section(homeRowFavorite, uiText("FAVORITES", "FAVORITOS"), m.favoritesView(inner))
	if recent := m.recentView(inner); recent != "" {
		section(homeRowRecent, uiText("RECENT", "RECENTES"), recent)
	}
	return visibleHomeLines(lines, focusLine, height, noticeStart, notice)
}

// nervBoard is the right column: the countdown of the highlighted episode, or
// the clock when nothing is.
func (m *searchHomeModel) nervBoard(width, height int) []string {
	var out []string
	if row, ok := m.currentRowForPanel(); ok {
		if panel := fitPanel(&m.theme, m.continuePanel(&m.continueAll[row.index]), width, height); panel != "" {
			out = strings.Split(panel, "\n")
		}
	}
	if out == nil {
		out = nervClockPanel(&m.theme, m.now(), width, frameNo())
	}
	if len(out) > height {
		out = out[:max(height, 0)]
	}
	return out
}

// nervClockPanel is the board's resting instrument: the time where the user is.
func nervClockPanel(theme *Theme, now time.Time, width, frame int) []string {
	clock := now.Format("15:04")
	if frame%8 >= 4 {
		clock = strings.ReplaceAll(clock, ":", ";")
	}
	var body []string
	for _, row := range bigClock(clock) {
		body = append(body, strings.Repeat(" ", max((width-4-lipgloss.Width(row))/2, 0))+theme.Primary.Render(row))
	}
	return nervSectionBox(theme, uiText("CLOCK", "RELÓGIO"), "", strings.Join(body, "\n"), width)
}
