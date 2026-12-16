package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The rest of the NERV layout: each screen's name on the console, the monitor
// frame around it, the loading screen, the transition between screens and the
// data transfer.

// nervScreen is how the console names one screen.
type nervScreen struct{ en, pt string }

// nervScreens is keyed by the last step of a breadcrumb.
var nervScreens = map[string]nervScreen{
	"searching":   {"SEARCHING", "BUSCANDO"},
	"results":     {"RESULTS", "RESULTADOS"},
	"seasons":     {"SEASONS", "TEMPORADAS"},
	"episodes":    {"EPISODES", "EPISÓDIOS"},
	"quality":     {"QUALITY", "QUALIDADE"},
	"playback":    {"PLAYING", "REPRODUZINDO"},
	"player":      {"PLAYING", "REPRODUZINDO"},
	"watch":       {"PLAYING", "REPRODUZINDO"},
	"watch range": {"RANGE", "INTERVALO"},
	"next":        {"NEXT EPISODE", "PRÓXIMO EPISÓDIO"},
	"audio":       {"AUDIO", "ÁUDIO"},
	"subtitles":   {"SUBTITLES", "LEGENDAS"},
	"downloads":   {"DOWNLOADS", "DOWNLOADS"},
	"download":    {"DOWNLOAD", "DOWNLOAD"},
}

// nervScreenLabel is the title on the header rule: the screen's own, and
// nothing on the home screen or anywhere without one.
func nervScreenLabel(breadcrumb string) string {
	steps := breadcrumbSteps(breadcrumb)
	if len(steps) == 0 {
		return ""
	}
	screen, ok := nervScreens[strings.ToLower(steps[len(steps)-1])]
	if !ok {
		return ""
	}
	return uiText(screen.en, screen.pt)
}

// The loading screen.

// doneGloss is the one Japanese word of a finished download.
const doneGloss = "完了"

// loadingScreen draws the whole terminal while something loads: what is
// loading and a hairline with a bright stretch sweeping along it. It says no
// more than it knows, which is that the work is running. A small terminal gets
// the title alone.
func loadingScreen(theme *Theme, title string, frame, width, height int) []string {
	if theme.Classic {
		return classicLoadingScreen(theme, title, frame, width, height)
	}
	title = singleLine(title)
	center := func(text string) string {
		text = ansi.Truncate(text, width, "")
		return strings.Repeat(" ", max((width-lipgloss.Width(text))/2, 0)) + text
	}
	block := []string{center(theme.Primary.Render(ansi.Truncate(title, max(width-4, 1), "…")))}
	if width >= bootMinWidth && height >= bootMinHeight {
		sweep := min(width-8, 36)
		block = []string{
			center(theme.Muted.Render(uiText("LOADING", "CARREGANDO"))), "",
			block[0], "",
			center(nervScan(theme, drawGlyph("─", "-"), sweep, 0, frame)),
		}
	}
	out := make([]string, height)
	top := max((height-len(block))/2, 0)
	for i, line := range block {
		if top+i < height {
			out[top+i] = line
		}
	}
	return out
}

// The transition between screens.

// wipeFrames is how long a new screen takes to open.
const wipeFrames = 3

// nervWipe opens a screen from the middle outward, a thin line at each edge. step runs from 1 to wipeFrames; after that the content is
// whole.
func nervWipe(theme *Theme, content string, step, width, height int) string {
	if theme.Classic {
		return classicNervWipe(theme, content, step, width, height)
	}
	if step < 1 || step > wipeFrames || width < 1 || height < 3 {
		return content
	}
	lines := strings.Split(content, "\n")
	// Ease out so the central rows are visible on the first frame.
	span := wipeFrames + 1
	remaining := span - step
	half := min(height*(span*span-remaining*remaining)/(2*span*span), height/2-1)
	top, bottom := height/2-half-1, height/2+half
	out := make([]string, height)
	for i := range out {
		switch {
		case i == top || i == bottom:
			out[i] = theme.Border.Render(strings.Repeat("─", width))
		case i > top && i < bottom && i < len(lines):
			out[i] = lines[i]
		}
	}
	return strings.Join(out, "\n")
}

// The data transfer.

// nervClock is the frame for a screen drawn outside the frame clock, such as
// a transfer, which redraws on its own progress.
var nervClock = func() int {
	if !animationsOn() {
		return 0
	}
	return int(time.Now().UnixMilli() / animInterval.Milliseconds() % 1_000_000)
}

// renderNERVTransfer is RenderTransfer in the control room: the percentage in
// the battery timer's figures, the work listed under a titled frame, and a
// banner for the outcome.
func renderNERVTransfer(theme *Theme, t *Transfer, width, frame int) string {
	if theme.Classic {
		return classicRenderNERVTransfer(theme, t, width, frame)
	}
	head := theme.Header.Render("GOANIME") + "  " + theme.Primary.Render(strings.ToUpper(singleLine(t.Label)))
	rule := min(width, 76)
	lines := []string{"", head, nervLabelRule(theme, rule, "", frame)}
	if title := singleLine(t.Title); title != "" {
		lines = append(lines, " "+theme.Text.Bold(true).Render(title))
	}
	if detail := singleLine(t.Detail); detail != "" {
		lines = append(lines, " "+theme.Muted.Render(detail))
	}

	percent := fmt.Sprintf("%d", int(clampPercent(t.Percent)*100+0.5))
	style := theme.Primary
	if t.State == TransferFailed {
		style = theme.Notice
	}
	if width >= bootMinWidth {
		lines = append(lines, "")
		for i, row := range bigClock(percent) {
			if i == 2 {
				row += " %"
			}
			lines = append(lines, "  "+style.Render(row))
		}
		lines = append(lines, "")
	}
	lines = append(lines, " "+t.Bar+theme.Text.Bold(true).Render(fmt.Sprintf("%5s%%", percent)))
	if stats := singleLine(t.Stats); stats != "" {
		lines = append(lines, " "+theme.Muted.Render(stats))
	}
	if rows := renderTaskRows(theme, t.Tasks); len(rows) > 0 {
		lines = append(lines, "")
		lines = append(lines, rows...)
	}

	status := singleLine(t.Status)
	outcome := func(word, gloss, fallback string, failed bool) {
		if ShowJapanese() {
			word = gloss + " " + word
		}
		if status == "" {
			status = fallback
		}
		plate := theme.Header.Render(word)
		if failed {
			side := max(min((rule-lipgloss.Width(plate))/2, 12), 0)
			plate = hazardRun(&theme.Alert, &theme.Border, side, frame, 1) + theme.Alert.Reverse(true).Render(" "+word+" ") +
				hazardRun(&theme.Alert, &theme.Border, side, frame, -1)
		}
		lines = append(lines, "", plate, " "+theme.Text.Render(status))
	}
	switch t.State {
	case TransferDone:
		outcome(uiText("COMPLETE", "CONCLUÍDO"), doneGloss, uiText("Done", "Concluído"), false)
		cheer := uiText("Congratulations!", "Parabéns!")
		if ShowJapanese() {
			cheer = congratulationsGloss + "  " + cheer
		}
		lines = append(lines, " "+theme.Primary.Render(cheer))
	case TransferFailed:
		outcome(uiText("EMERGENCY", "EMERGÊNCIA"), emergencyGloss, uiText("Failed", "Falhou"), true)
	default:
		if status != "" {
			lines = append(lines, "", " "+theme.Soft.Render(status))
		}
		lines = append(lines, "", " "+theme.Keycap.Render("ctrl+c")+theme.Footer.Render(uiText(" cancel", " cancelar")))
	}
	lines = append(lines, "") // see RenderTransfer
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "")
	}
	return strings.Join(lines, "\n")
}
