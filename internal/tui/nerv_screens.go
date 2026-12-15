package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The rest of the NERV layout: each screen's name on the console, the monitor
// frame around it, the loading screen, the transition between screens and the
// data transfer.

// nervScreen is how the console names one screen.
type nervScreen struct{ en, pt, gloss string }

// nervScreens is keyed by the last step of a breadcrumb.
var nervScreens = map[string]nervScreen{
	"searching":   {"TARGET SEARCH", "BUSCA DE ALVO", "索敵中"},
	"results":     {"TARGET ANALYSIS", "ANÁLISE DE ALVO", "分析結果"},
	"seasons":     {"OPERATION SELECT", "SELEÇÃO DE OPERAÇÃO", "選定"},
	"episodes":    {"SORTIE SELECT", "SELEÇÃO DE SURTIDA", "出動選定"},
	"quality":     {"VISUAL CALIBRATION", "CALIBRAGEM VISUAL", "画質設定"},
	"playback":    {"ENTRY PLUG", "PLUGUE DE ENTRADA", "連結"},
	"player":      {"ENTRY PLUG", "PLUGUE DE ENTRADA", "連結"},
	"watch":       {"ENTRY PLUG", "PLUGUE DE ENTRADA", "連結"},
	"watch range": {"OPERATION RANGE", "ALCANCE DA OPERAÇÃO", "選定"},
	"next":        {"NEXT EPISODE PREVIEW", "PRÓXIMO EPISÓDIO", serviceGloss},
	"audio":       {"COMM CHANNEL", "CANAL DE ÁUDIO", "通信"},
	"subtitles":   {"TRANSCRIPT", "TRANSCRIÇÃO", "字幕"},
	"downloads":   {"MEDIA ARCHIVE", "ARQUIVO DE MÍDIA", "保管庫"},
	"download":    {"DATA TRANSFER", "TRANSFERÊNCIA", "受信"},
}

// nervScreenLabel is the title on the header rule: the screen's own, or the
// MAGI's on the home screen and anywhere without one.
func nervScreenLabel(breadcrumb string) string {
	steps := breadcrumbSteps(breadcrumb)
	if len(steps) == 0 {
		return magiLabel
	}
	screen, ok := nervScreens[strings.ToLower(steps[len(steps)-1])]
	if !ok {
		return magiLabel
	}
	label := uiText(screen.en, screen.pt)
	if ShowJapanese() {
		label += " // " + screen.gloss
	}
	return label
}

// hudMinWidth is the narrowest terminal that gets the monitor frame; below it
// the columns are worth more than the frame.
const hudMinWidth = 72

// hudInset is the columns the monitor frame takes from the body.
const hudInset = 4

// nervMonitor frames a body like a monitor in the control room: corner
// brackets and a tick ruler down both sides. body is width cells wide and
// height rows; the result is hudInset cells wider.
func nervMonitor(theme *Theme, body string, width, height int) string {
	lines := strings.Split(body, "\n")
	out := make([]string, height)
	for i := range height {
		line := ""
		if i < len(lines) {
			line = ansi.Truncate(lines[i], width, "")
		}
		left, right := " ", " "
		switch {
		case i == 0:
			left, right = "┌", "┐"
		case i == height-1:
			left, right = "└", "┘"
		case i%4 == 0:
			left, right = "├", "┤"
		case i%2 == 0:
			left, right = "│", "│"
		}
		out[i] = theme.Border.Render(left) + " " + line +
			strings.Repeat(" ", max(width-lipgloss.Width(line), 0)) + " " + theme.Border.Render(right)
	}
	return strings.Join(out, "\n")
}

// The loading screen.

// Japanese of the loading screen. Each character must be in fonts/glyphs.txt.
const (
	loadingGloss = "解析中"
	doneGloss    = "完了"
)

// loadingPhases are the steps of an entry plug launch, shown one after
// another while something loads. They are the series' ritual, not a report
// of the work, which gives none.
var loadingPhases = []struct{ en, pt, gloss string }{
	{"ENTRY PLUG INSERTED", "PLUGUE DE ENTRADA INSERIDO", "エントリープラグ"},
	{"LCL FLOODING", "INUNDANDO COM LCL", "注水開始"},
	{"A10 NERVE CONNECTION", "CONEXÃO NERVOSA A10", "連結"},
	{"SYNCHRONIZATION START", "SINCRONIZAÇÃO INICIADA", "同調開始"},
}

// phaseFrames is how long each step takes to appear.
const phaseFrames = 4

// nervWave is rows of the sync waveform, two levels to a row.
func nervWave(style *lipgloss.Style, width, rows, frame int) []string {
	heights := make([]int, width)
	for x := range heights {
		t := float64(x)*0.35 - float64(frame)*0.6
		v := 0.5 + 0.35*math.Sin(t) + 0.15*math.Sin(t*2.7)
		heights[x] = min(max(int(v*float64(rows*2)+0.5), 1), rows*2)
	}
	out := make([]string, rows)
	for r := range rows {
		floor := (rows - 1 - r) * 2
		var b strings.Builder
		for _, h := range heights {
			switch {
			case h >= floor+2:
				b.WriteString("█")
			case h == floor+1:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		out[r] = style.Render(b.String())
	}
	return out
}

// loadingScreen draws the whole terminal while something loads: the launch
// sequence, the title of the work and the sync waveform. A small terminal
// gets the title alone.
func loadingScreen(theme *Theme, title string, frame, width, height int) []string {
	title = singleLine(title)
	center := func(text string) string {
		text = ansi.Truncate(text, width, "")
		return strings.Repeat(" ", max((width-lipgloss.Width(text))/2, 0)) + text
	}
	head := uiText("ANALYZING", "ANALISANDO")
	if ShowJapanese() {
		head += " // " + loadingGloss
	}
	if width >= 62 {
		head = "NERV  /  " + nervStation() + "  /  " + head
	}
	banner := func(dir int) string {
		plate := theme.Header.Render(head) // the style pads it
		side := (width - lipgloss.Width(plate)) / 2
		if side < 1 {
			return hazardRun(&theme.Primary, &theme.Border, width, frame, dir)
		}
		return hazardRun(&theme.Primary, &theme.Border, side, frame, dir) + plate +
			hazardRun(&theme.Primary, &theme.Border, width-side-lipgloss.Width(plate), frame, -dir)
	}

	var block []string
	name := theme.Primary.Render(ansi.Truncate(title, max(width-4, 1), "…"))
	if width < bootMinWidth || height < bootMinHeight {
		block = []string{center(name), center(hazardRun(&theme.Primary, &theme.Border, min(width, 16), frame, 1))}
	} else {
		block = []string{banner(1), "", center(name), ""}
		label := func(en, pt, gloss string) string {
			if ShowJapanese() && ansi.StringWidth(gloss+"  "+uiText(en, pt))+2 <= width {
				return gloss + "  " + uiText(en, pt)
			}
			return uiText(en, pt)
		}
		longest := 0 // the steps share one left edge
		for _, phase := range loadingPhases {
			longest = max(longest, lipgloss.Width(label(phase.en, phase.pt, phase.gloss)))
		}
		for i, phase := range loadingPhases {
			line := ""
			if frame >= i*phaseFrames || frame == 0 {
				mark, style := drawGlyph("■", "#"), theme.PanelLabel.UnsetBackground()
				if frame > 0 && frame < (i+1)*phaseFrames {
					mark, style = drawGlyph("▶", ">"), theme.Primary
				}
				text := label(phase.en, phase.pt, phase.gloss)
				text += strings.Repeat(" ", longest-lipgloss.Width(text))
				line = center(style.Render(mark + " " + text))
			}
			block = append(block, line)
		}
		away := uiText("I mustn't run away", "Não posso fugir")
		if ShowJapanese() {
			away = runAwayGloss + "  " + away
		}
		block = append(block, "", center(theme.Muted.Render(away)), "")
		wave := min(width-8, 88)
		rows := min(7, height-16)
		if height < 20 {
			rows = 1
		}
		for _, line := range syncScope(theme, wave+4, rows+2, frame) {
			block = append(block, center(line))
		}
		if len(block)+2 <= height {
			block = append(block, "", banner(-1))
		}
		if plates := seelePlates(theme, width, frame); len(block)+len(plates)+1 <= height {
			block = append(append(block, ""), plates...)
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

// nervWipe opens a screen from the middle outward, a line of warning stripes
// at each edge. step runs from 1 to wipeFrames; after that the content is
// whole.
func nervWipe(theme *Theme, content string, step, width, height int) string {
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
			out[i] = hazardRun(&theme.Primary, &theme.Border, width, step, 1)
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
	head := theme.Header.Render("GOANIME") + "  " + theme.Primary.Render(strings.ToUpper(singleLine(t.Label)))
	if gloss := singleLine(t.Gloss); gloss != "" && ShowJapanese() {
		head += theme.Gloss.Render("  " + gloss)
	}
	rule := min(width, 76)
	lines := []string{"", head, nervLabelRule(theme, rule, nervScreenLabel("download"), frame)}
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
		var trace []string
		if rule >= 56 && t.State == TransferRunning {
			trace = nervScope(theme, rule-21, 3, frame)
		}
		for i, row := range bigClock(percent) {
			if i == 2 {
				row += " %"
			}
			line := "  " + style.Render(row)
			if trace != nil {
				line += strings.Repeat(" ", max(18-lipgloss.Width(line), 0)) + theme.Border.Render("│  ") + trace[i]
			}
			lines = append(lines, line)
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
	outcome := func(word, gloss, fallback string) {
		if ShowJapanese() {
			word = gloss + " " + word
		}
		if status == "" {
			status = fallback
		}
		plate := theme.Header.Render(word)
		side := max(min((rule-lipgloss.Width(plate))/2, 12), 0)
		lines = append(lines, "",
			hazardRun(&theme.Primary, &theme.Border, side, frame, 1)+plate+hazardRun(&theme.Primary, &theme.Border, side, frame, -1),
			" "+theme.Text.Render(status))
	}
	switch t.State {
	case TransferDone:
		outcome(uiText("MISSION COMPLETE", "MISSÃO CUMPRIDA"), doneGloss, uiText("Done", "Concluído"))
		cheer := uiText("Congratulations!", "Parabéns!")
		if ShowJapanese() {
			cheer = congratulationsGloss + "  " + cheer
		}
		lines = append(lines, " "+theme.Primary.Render(cheer))
	case TransferFailed:
		outcome(uiText("EMERGENCY", "EMERGÊNCIA"), emergencyGloss, uiText("Failed", "Falhou"))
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
