package tui

import (
	_ "embed"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	welcomeDragonWidth  = 34
	welcomeDragonHeight = 13
	welcomeFrames       = 64
	welcomeInterval     = 40 * time.Millisecond
)

// Each digit is a hand-shaded level on the dragon, from shadow to rim light.
//
//go:embed assets/welcome-dragon.txt
var dragonSprite string

var dragonRows = strings.Split(strings.ReplaceAll(strings.TrimRight(dragonSprite, "\r\n"), "\r\n", "\n"), "\n")

type welcomeTickMsg struct{}

func welcomeTick() tea.Cmd {
	return tea.Tick(welcomeInterval, func(time.Time) tea.Msg { return welcomeTickMsg{} })
}

// claimWelcome uses exclusive creation so simultaneous launches share one intro.
func claimWelcome(configDir string) bool {
	dir := filepath.Join(configDir, "goanime")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer func() { _ = root.Close() }()
	file, err := root.OpenFile("tui-welcome-seen", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	return file.Close() == nil
}

func (m *searchHomeModel) advanceWelcome() tea.Cmd {
	if m.welcomeFrame > 0 && m.welcomeFrame < welcomeFrames {
		m.welcomeFrame++
		return welcomeTick()
	}
	m.welcomeFrame = 0
	return nil
}

func (m *searchHomeModel) resizeWelcome(width, height int) tea.Cmd {
	if width < welcomeDragonWidth || height < welcomeDragonHeight+4 {
		m.welcomeFrame = 0
		return nil
	}
	if m.claimWelcome == nil {
		return nil
	}
	claim := m.claimWelcome
	m.claimWelcome = nil
	if !claim() {
		return nil
	}
	m.welcomeFrame = 1
	return welcomeTick()
}

func welcomeSupported(ansiTerminal, plain bool, covered func(rune) bool) bool {
	return !parseBool(os.Getenv("GOANIME_SKIP_INTRO")) && ansiTerminal && !plain && covered('▀') && covered('▄')
}

// Levels 1–6 model the scales. Levels 7–9 are ember, flame and white-hot core.
func welcomePalette() [10]color.Color {
	tone := lipgloss.LightDark(ThemeIsDark())
	return [10]color.Color{
		nil,
		tone(lipgloss.Color("#28191A"), lipgloss.Color("#542225")),
		tone(lipgloss.Color("#4C1A1B"), lipgloss.Color("#762425")),
		tone(lipgloss.Color("#771E21"), lipgloss.Color("#9F2027")),
		tone(lipgloss.Color("#A51E25"), lipgloss.Color("#CE2529")),
		tone(lipgloss.Color("#AF3927"), lipgloss.Color("#EB4934")),
		tone(lipgloss.Color("#775549"), lipgloss.Color("#D6B29A")),
		tone(lipgloss.Color("#B04623"), lipgloss.Color("#F45127")),
		tone(lipgloss.Color("#AC640C"), lipgloss.Color("#FF9933")),
		tone(lipgloss.Color("#87481A"), lipgloss.Color("#FFE9BC")),
	}
}

func dragonPixel(x, y, frame, gape int) int {
	if y < 0 || y >= len(dragonRows) || x < 0 {
		return 0
	}
	level := 0
	if row := dragonRows[y]; x < len(row) && row[x] != ' ' {
		level = int(row[x] - '0')
	}
	// The lower jaw hinges beneath the cheek. The fang stays on the upper jaw.
	if x >= 3 && x <= 25 {
		jaw := 28 + (25-x)*gape/22
		switch {
		case x >= 6 && x <= 9 && y >= 28 && y <= 31-(x-6)/2:
			level = 6
		case x >= 15 && x <= 17 && y >= 27 && y <= 29:
			level = 5
		case y == jaw:
			level = 4
		case y > jaw && y <= jaw+2+x/12:
			level = 2
		}
	}
	if level == 0 {
		return 0
	}
	// Light catches the rim before the rest of each plate emerges.
	front := 5*frame + 9
	distance := x + max(25-y, y-25)/2
	if distance > front {
		return 0
	}
	if distance > front-8 {
		return max(1, level-3)
	}
	// Reflected fire travels from the lower muzzle up the cheek.
	reach := min((frame-20)*4, (46-frame)*2, 32)
	if x+2*max(28-y, y-28) < reach {
		return min(7, level+2)
	}
	return level
}

func firePixel(d, y, frame int) int {
	age := frame - 21
	for i, start := range [...]int{32, 36, 39} {
		t := frame - start
		if t >= 0 && t < 17 && d == 14+6*i+t/2 && y == 27-2*i-t/2 {
			return 7
		}
	}
	reach := min(39, age*7)
	if d < 0 || d > reach || d < (age-18)*4 {
		return 0
	}
	// Two tongues peel away from the jet, tapering to different lengths.
	pos := float64(d)
	center := 29 - pos*0.07
	wave := math.Sin(pos*0.24 - float64(age)*0.62)
	taper := min(1.0, float64(reach-d+1)/9)
	radius := (1.5 + pos*0.17) * taper
	offset := float64(y) - center
	heat := 1 - math.Abs(offset-wave*pos*0.045)/radius
	switch {
	case heat > 0.56:
		return 9
	case heat > 0.16:
		return 8
	case heat > 0 || (d > 9 && d < reach-3 && math.Abs(offset+pos*0.13+wave*1.5) < 0.85):
		return 7
	default:
		return 0
	}
}

// Render vertical pairs of square pixels in one terminal cell. A transparent
// half keeps the user's terminal background along the silhouette.
func (m *searchHomeModel) welcomeView(width, height int) string {
	frame := m.welcomeFrame
	title := renderWelcomeTitle(width, ThemeIsDark())
	if frame < 21 {
		title = strings.Repeat("\n", lipgloss.Height(title)-1)
	}
	rows := min(23, height-lipgloss.Height(title)-2)
	cols := min(108, width)
	// Frame both the crown and the entire jet from the first beat. Only the
	// mandible moves; the silhouette stays planted throughout the exhale.
	scale := min(float64(rows*2)/54, float64(cols)/112)
	open := max(0.0, min(1.0, float64(frame-16)/5, float64(49-frame)/7))
	gape := 3 + int(math.Round(6*open))
	pixel := func(col, row int) int {
		y := int(math.Floor((float64(row)+0.5-float64(rows))/scale + 26))
		x := int(math.Floor((float64(col)+0.5-float64(cols)/2)/scale + 17))
		if level := dragonPixel(x, y, frame, gape); level != 0 {
			return level
		}
		return firePixel(8-x, y-2, frame)
	}
	palette := welcomePalette()
	art := renderWelcomePixels(cols, rows, palette, pixel)
	card := lipgloss.JoinVertical(lipgloss.Center, art, "", title, m.theme.Muted.Render(uiText("esc · skip", "esc · pular")))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, card)
}

func renderWelcomePixels(cols, rows int, palette [10]color.Color, pixel func(int, int) int) string {
	var art strings.Builder
	for row := range rows {
		var run strings.Builder
		var fg, bg int
		flush := func() {
			if run.Len() == 0 {
				return
			}
			style := lipgloss.NewStyle()
			if fg != 0 {
				style = style.Foreground(palette[fg])
			}
			if bg != 0 {
				style = style.Background(palette[bg])
			}
			art.WriteString(style.Render(run.String()))
			run.Reset()
		}
		for col := range cols {
			top, bottom := pixel(col, 2*row), pixel(col, 2*row+1)
			glyph := '▀'
			if top == 0 {
				top, bottom = bottom, 0
				glyph = '▄'
				if top == 0 {
					glyph = ' '
				}
			}
			if top != fg || bottom != bg {
				flush()
				fg, bg = top, bottom
			}
			run.WriteRune(glyph)
		}
		flush()
		if row < rows-1 {
			art.WriteByte('\n')
		}
	}
	return art.String()
}
