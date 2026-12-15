package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The NERV layout, drawn by the Evangelion themes only. It follows the control
// room of the series and of the reference "Evangelion UI": framed panels with
// a title in the top rule, warning stripes, and the countdown of the internal
// battery, here counting what is left of the episode. Every part keeps the
// height of the standard layout's header and footer, so the screens lay out
// the same; only what is inside the frames changes.

// Japanese of the layout. Each character must be in fonts/glyphs.txt.
const (
	nervGloss       = "特務機關"
	countdownGloss  = "活動限界まで"
	emergencyGloss  = "緊急事態"
	syncRatioGloss  = "同調率"
	nervName        = "NERV"
	magiLabel       = "MAGI SYSTEM"
	dogmaLabel      = "NERV // CENTRAL DOGMA"
	patternPlate    = "PATTERN BLUE"
	nervPlateMinCol = 100
)

// nervRuleMinWidth is the narrowest terminal that gets stripes and a label on
// a rule; below it the rule is plain.
const nervRuleMinWidth = 24

// boxSet is the line drawing of a frame.
type boxSet struct{ tl, tr, bl, br, h, v, ml, mr string }

// frame returns the heavy box lines, or ASCII where the console cannot draw
// them.
func frame() boxSet {
	if !GlyphCovered('━') {
		return boxSet{"+", "+", "+", "+", "=", "|", "+", "+"}
	}
	return boxSet{"┏", "┓", "┗", "┛", "━", "┃", "┣", "┫"}
}

// nervHeaderRule is the line under the header: warning stripes at both ends
// and the MAGI title between them.
func nervHeaderRule(theme *Theme, width int) string {
	return nervLabelRule(theme, width, magiLabel, frameNo())
}

// nervLabelRule is warning stripes at both ends and title between them.
func nervLabelRule(theme *Theme, width int, title string, frame int) string {
	if width < nervRuleMinWidth {
		return theme.Border.Render(strings.Repeat("─", width))
	}
	n := min(width/6, 14)
	in := hazardRun(&theme.Primary, &theme.Border, n, frame, 1)
	out := hazardRun(&theme.Primary, &theme.Border, n, frame, -1)
	middle := width - 2*n
	label := " " + title + " "
	rest := middle - lipgloss.Width(label)
	if rest < 2 {
		return in + theme.Border.Render(strings.Repeat("─", middle)) + out
	}
	left := rest / 2
	return in + theme.Border.Render(strings.Repeat("─", left)) + theme.Selected.Render(label) +
		theme.Border.Render(strings.Repeat("─", rest-left)) + out
}

// nervFooterRule is the line above the keys, signed at the right.
func nervFooterRule(theme *Theme, width int) string {
	label := " " + dogmaLabel + " "
	if width < len(label)+8 {
		return theme.Border.Render(strings.Repeat("─", width))
	}
	station := " " + nervStation() + " "
	if width < len(label)+len(station)+12 {
		station = ""
	}
	return theme.PanelLabel.Render(station) + theme.Border.Render(strings.Repeat("─", width-len(label)-len(station)-2)) + theme.Primary.Render(label) +
		theme.Border.Render("──")
}

// nervBrand is what stands beside the GOANIME block: the agency in Japanese
// where the font draws it, in Latin letters otherwise.
func nervBrand(japanese bool) string {
	if japanese {
		return nervGloss + " " + nervName
	}
	return nervName
}

// nervTitleRule is a frame's top or divider line with a title in it:
// "┏━ CONTINUE // 再開 ━━━┓". The title is cut to fit and left out when there
// is no room for it.
func nervTitleRule(theme *Theme, border *lipgloss.Style, left, right, title, gloss string, width int) string {
	b := frame()
	inner := max(width-2, 0)
	label := strings.ToUpper(singleLine(title))
	if gloss = singleLine(gloss); gloss != "" && ShowJapanese() && lipgloss.Width(label+" // "+gloss) <= inner-4 {
		label += " // " + gloss
	}
	label = ansi.Truncate(label, max(inner-4, 0), "…")
	if label == "" {
		return border.Render(left + strings.Repeat(b.h, inner) + right)
	}
	text := " " + label + " "
	return border.Render(left+b.h) + theme.PanelLabel.Render(text) +
		border.Render(strings.Repeat(b.h, max(inner-1-lipgloss.Width(text), 0))+right)
}

// nervDigits are three-row seven-segment figures, three cells wide; the colon
// is one.
var nervDigits = map[rune][3]string{
	'0': {"█▀█", "█ █", "▀▀▀"},
	'1': {"▀█ ", " █ ", "▀▀▀"},
	'2': {"▀▀█", "█▀▀", "▀▀▀"},
	'3': {"▀▀█", " ▀█", "▀▀▀"},
	'4': {"█ █", "▀▀█", "  ▀"},
	'5': {"█▀▀", "▀▀█", "▀▀▀"},
	'6': {"█▀▀", "█▀█", "▀▀▀"},
	'7': {"▀▀█", "  █", "  ▀"},
	'8': {"█▀█", "█▀█", "▀▀▀"},
	'9': {"█▀█", "▀▀█", "▀▀▀"},
	':': {"▄", "▀", " "},
	';': {" ", " ", " "}, // the colon between two blinks
}

// bigClock draws a clock such as "11:56" three rows tall. Characters that are
// not digits or colons are skipped.
func bigClock(clock string) []string {
	rows := [3][]string{}
	for _, r := range clock {
		glyph, ok := nervDigits[r]
		if !ok {
			continue
		}
		for i := range rows {
			rows[i] = append(rows[i], glyph[i])
		}
	}
	out := make([]string, 3)
	for i := range rows {
		out[i] = strings.Join(rows[i], " ")
	}
	return out
}

// nervLayout is how much of a panel is drawn.
type nervLayout struct{ big, compact, tip bool }

// nervPanel draws panel content as a NERV frame, width cells wide and at most
// maxHeight rows tall. Like fitPanel it tries the fullest form first and
// returns "" rather than a cut panel.
func nervPanel(theme *Theme, content *panelContent, width, maxHeight int) string {
	if width < minPanelWidth {
		return ""
	}
	inner := width - 4 // the two sides and a cell of air on each
	for _, l := range []nervLayout{
		{big: true, tip: true},
		{big: true, compact: true, tip: true},
		{big: true, compact: true},
		{compact: true},
	} {
		rows := nervRows(theme, content, width, inner, l)
		if len(rows) <= maxHeight {
			return strings.Join(rows, "\n")
		}
	}
	return ""
}

// nervRows lays out the whole frame for one layout.
func nervRows(theme *Theme, c *panelContent, width, inner int, l nervLayout) []string {
	b := frame()
	fill := theme.PanelText
	border := theme.NERVBorder
	row := func(text string) string {
		text = ansi.Truncate(text, inner, "")
		return border.Render(b.v) + fill.Render(" ") + text +
			fill.Render(strings.Repeat(" ", max(inner-lipgloss.Width(text), 0)+1)) + border.Render(b.v)
	}
	center := func(text string) string {
		pad := max(inner-lipgloss.Width(text), 0) / 2
		return row(fill.Render(strings.Repeat(" ", pad)) + text)
	}

	out := []string{nervTitleRule(theme, &theme.NERVBorder, b.tl, b.tr, c.label, c.gloss, width)}
	if p := c.progress; p != nil {
		out = append(out, nervCountdown(theme, p, inner, l, row, center)...)
		if p.duration > 0 {
			ratio := min(max(p.position/p.duration, 0), 1)
			out = append(out, nervTitleRule(theme, &theme.NERVBorder, b.ml, b.mr, uiText("SYNCHRO RATIO", "TAXA DE SINCRONIA"), syncRatioGloss, width))
			value := fmt.Sprintf("%5.1f%%", ratio*100)
			barWidth := inner - lipgloss.Width(value) - 2
			line := theme.PanelLabel.Render(value)
			if barWidth >= 6 {
				line += fill.Render("  ") + nervBar(theme, barWidth, ratio, frameNo())
			}
			out = append(out, row(line), nervTitleRule(theme, &theme.NERVBorder, b.ml, b.mr, "", "", width))
		}
	}

	body := *c
	body.progress = nil
	if !l.tip {
		body.tip = ""
	}
	// panelLines starts with the heading, which the top rule already carries.
	for _, line := range panelLines(theme, &body, inner, l.compact)[1:] {
		out = append(out, row(line))
	}
	return append(out, border.Render(b.bl+strings.Repeat(b.h, max(width-2, 0))+b.br))
}

// nervCountdown is what is left of the episode, as the battery timer of an
// Evangelion: big red figures under a warning banner, or one line when the
// panel is short. An unknown duration shows dashes.
func nervCountdown(theme *Theme, p *panelProgress, inner int, l nervLayout, row, center func(string) string) []string {
	if p.duration <= 0 {
		return []string{row(theme.PanelValue.Render("--:-- / --:--"))}
	}
	f := frameNo()
	left := FormatClock(max(p.duration-p.position, 0))
	title := uiText("TIME REMAINING", "TEMPO RESTANTE")
	if f%8 >= 4 {
		left = strings.ReplaceAll(left, ":", ";")
	}
	digits := bigClock(left)
	if !l.big || lipgloss.Width(digits[0]) > inner {
		return []string{row(theme.Alert.Render(FormatClock(max(p.duration-p.position, 0))) + theme.PanelMuted.Render("  "+title))}
	}

	// The last tenth of the episode is the series' emergency.
	emergency := p.position >= p.duration*0.9
	word, gloss := title, countdownGloss
	if emergency {
		word, gloss = uiText("EMERGENCY", "EMERGÊNCIA"), emergencyGloss
	}
	banner := word
	if ShowJapanese() && lipgloss.Width(gloss)+4 <= inner {
		banner = gloss
	}
	banner = ansi.Truncate(" "+banner+" ", inner, "")
	bannerStyle := theme.Alert
	if emergency && f%8 >= 4 {
		bannerStyle = bannerStyle.Reverse(true)
	}
	side := (inner - lipgloss.Width(banner)) / 2
	out := []string{row(hazardRun(&theme.Alert, &theme.PanelTrack, side, f, 1) + bannerStyle.Render(banner) +
		hazardRun(&theme.Alert, &theme.PanelTrack, inner-side-lipgloss.Width(banner), f, -1))}
	for _, d := range digits {
		out = append(out, center(theme.Alert.Render(d)))
	}
	if banner != " "+title+" " {
		out = append(out, center(theme.PanelMuted.Render(ansi.Truncate(title, inner, "…"))))
	}
	return out
}

// nervQueryBox is the search box with the console's title in its top rule.
func nervQueryBox(theme *Theme, content string, width int, focused bool) string {
	b := frame()
	border := theme.Muted
	if focused {
		border = lipgloss.NewStyle().Foreground(theme.Primary.GetForeground())
	}
	w := max(width, 10)
	inner := w - 4
	text := ansi.Truncate(content, inner, "")
	title := uiText("MAGI SEARCH", "BUSCA MAGI")
	if gloss := stepGlosses["search"]; ShowJapanese() && lipgloss.Width(title+" // "+gloss) <= w-6 {
		title += " // " + gloss
	}
	title = " " + ansi.Truncate(title, max(w-6, 0), "") + " "
	return strings.Join([]string{
		border.Render(b.tl+b.h) + theme.Primary.Render(title) + border.Render(strings.Repeat(b.h, max(w-3-lipgloss.Width(title), 0))+b.tr),
		border.Render(b.v) + " " + text + strings.Repeat(" ", max(inner-lipgloss.Width(text), 0)) + " " + border.Render(b.v),
		border.Render(b.bl + strings.Repeat(b.h, w-2) + b.br),
	}, "\n")
}

// nervSection is a list heading as a console label: a filled tab, the name and
// its Japanese.
func nervSection(theme *Theme, label, gloss string) string {
	head := theme.Primary.Render(drawGlyph("▌", "|") + label)
	if gloss != "" && ShowJapanese() {
		head += theme.Faint.Render(" // ") + theme.Gloss.Render(gloss)
	}
	return head
}

// The three computers of the MAGI, which vote on the search as the sources
// answer.
var magiNames = [3]string{"MELCHIOR-1", "BALTHASAR-2", "CASPER-3"}

const (
	magiApprovedGloss = "可決"
	magiPendingGloss  = "審議中"
)

// magiApprovals is how many of the three computers have voted: one for each
// third of the sources that answered, all three only when every one did.
func magiApprovals(done, total int) int {
	if total <= 0 {
		return 0
	}
	return min(max(done, 0)*len(magiNames)/total, len(magiNames))
}

// magiVote is one computer's line: its name, and whether it has voted.
func magiVote(theme *Theme, name string, approved bool, inner int) string {
	mark, word, gloss, style := drawGlyph("□", "."), uiText("THINKING", "ANALISANDO"), magiPendingGloss, theme.PanelMuted
	if approved {
		mark, word, gloss, style = drawGlyph("■", "#"), uiText("AGREE", "APROVADO"), magiApprovedGloss, theme.PanelLabel
	} else if frameNo()%8 >= 4 {
		style = theme.PanelText // still deliberating: it pulses
	}
	if ShowJapanese() {
		word = gloss
	}
	left := mark + " " + name
	gap := max(inner-lipgloss.Width(left)-lipgloss.Width(word), 1)
	return style.Render(ansi.Truncate(left+strings.Repeat(" ", gap)+word, inner, "…"))
}

// nervSourcesPanel frames the lines of the SOURCES panel and, while a search
// runs (vote), adds the MAGI's vote under them when there is room. It returns
// "" rather than a cut panel.
func nervSourcesPanel(theme *Theme, lines []string, done, total int, vote bool, width, maxHeight int) string {
	b := frame()
	inner := width - 4
	row := func(text string) string {
		text = ansi.Truncate(text, inner, "")
		return theme.NERVBorder.Render(b.v) + theme.PanelText.Render(" ") + text +
			theme.PanelText.Render(strings.Repeat(" ", max(inner-lipgloss.Width(text), 0)+1)) + theme.NERVBorder.Render(b.v)
	}
	out := []string{nervTitleRule(theme, &theme.NERVBorder, b.tl, b.tr, uiText("SOURCES", "FONTES"), "ソース", width)}
	for _, line := range lines {
		out = append(out, row(line))
	}
	if vote && len(out)+len(magiNames)+2 <= maxHeight {
		gloss := magiPendingGloss
		if magiApprovals(done, total) == len(magiNames) {
			gloss = magiApprovedGloss
		}
		out = append(out, nervTitleRule(theme, &theme.NERVBorder, b.ml, b.mr, "MAGI", gloss, width))
		for i, name := range magiNames {
			out = append(out, row(magiVote(theme, name, i < magiApprovals(done, total), inner)))
		}
	}
	out = append(out, theme.NERVBorder.Render(b.bl+strings.Repeat(b.h, max(width-2, 0))+b.br))
	if len(out) > maxHeight {
		return ""
	}
	return strings.Join(out, "\n")
}
