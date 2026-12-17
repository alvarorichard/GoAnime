package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
)

// nervTheme is the Evangelion theme, with its layout on.
func nervTheme(t *testing.T) Theme {
	t.Helper()
	useThemeFS(t, themes.NewMemFS())
	SetThemeIsDark(true)
	require.NoError(t, SetActiveTheme("evangelion"))
	theme := CurrentTheme()
	require.True(t, theme.NERV)
	return theme
}

// classicTheme is the original NERV layout, dark.
func classicTheme(t *testing.T) Theme {
	t.Helper()
	useThemeFS(t, themes.NewMemFS())
	SetThemeIsDark(true)
	require.NoError(t, SetActiveTheme("evangelion-classic"))
	theme := CurrentTheme()
	require.True(t, theme.NERV && theme.Classic)
	return theme
}

func widest(block string) int {
	n := 0
	for line := range strings.SplitSeq(block, "\n") {
		n = max(n, ansi.StringWidth(line))
	}
	return n
}

// ruleViolations is the contract of the rules around the body: one line of the
// width asked, drawn with thin lines only, and the title, when there is one,
// at the left.
func ruleViolations(rule func(*Theme, int, string) string, theme *Theme) []string {
	var out []string
	for _, w := range []int{1, 10, nervRuleMinWidth - 1, nervRuleMinWidth, 30, 40, 80, 200} {
		line := ansi.Strip(rule(theme, w, "Episodes"))
		if ansi.StringWidth(line) != w || strings.Contains(line, "\n") {
			out = append(out, "wrong width")
		}
		if strings.ContainsAny(line, "╱╲▌█") {
			out = append(out, "stripes on a plain rule")
		}
		if titled := strings.Contains(line, "Episodes"); titled != (w >= nervRuleMinWidth) {
			out = append(out, "title at the wrong widths")
		}
	}
	if line := ansi.Strip(rule(theme, 80, "Episodes")); !strings.HasPrefix(line, "── Episodes ") {
		out = append(out, "title not at the left")
	}
	if line := ansi.Strip(rule(theme, 80, "")); strings.Trim(line, "─") != "" {
		out = append(out, "an untitled rule has text")
	}
	return out
}

func labelRule(th *Theme, w int, title string) string { return nervLabelRule(th, w, title, 0) }

func TestNERVRules(t *testing.T) {
	theme := nervTheme(t)
	assert.Empty(t, ruleViolations(labelRule, &theme))
	footer := ansi.Strip(nervFooterRule(&theme, 80))
	assert.Equal(t, strings.Repeat("─", 80), footer, "the footer is not signed")
}

func TestNERVRulesMeta(t *testing.T) {
	theme := nervTheme(t)
	striped := func(th *Theme, w int, title string) string {
		return hazardRun(&th.Primary, &th.Border, 4, 0, 1) + labelRule(th, w-4, title)
	}
	assert.NotEmpty(t, ruleViolations(striped, &theme), "stripes")
	centered := func(th *Theme, w int, title string) string {
		return th.Border.Render(strings.Repeat("─", 10)) + labelRule(th, w-10, title)
	}
	assert.NotEmpty(t, ruleViolations(centered, &theme), "title not at the left")
	short := func(th *Theme, w int, title string) string { return ansi.Truncate(labelRule(th, w, title), w-1, "") }
	assert.NotEmpty(t, ruleViolations(short, &theme), "one column short")
	untitled := func(th *Theme, w int, _ string) string { return labelRule(th, w, "Episodes") }
	assert.NotEmpty(t, ruleViolations(untitled, &theme), "an untitled rule with text")
}

// clockViolations is the contract of the big figures.
func clockViolations(draw func(string) []string) []string {
	var out []string
	rows := draw("0123456789:")
	if len(rows) != 3 {
		return []string{"not three rows"}
	}
	if ansi.StringWidth(rows[0]) != ansi.StringWidth(rows[1]) || ansi.StringWidth(rows[1]) != ansi.StringWidth(rows[2]) {
		out = append(out, "ragged rows")
	}
	seen := map[string]bool{}
	for _, d := range "0123456789" {
		key := strings.Join(draw(string(d)), "\n")
		if seen[key] {
			out = append(out, "two figures look alike")
		}
		seen[key] = true
	}
	if strings.Join(draw("1x2"), "\n") != strings.Join(draw("12"), "\n") {
		out = append(out, "unknown characters are drawn")
	}
	return out
}

func TestBigClock(t *testing.T) {
	assert.Empty(t, clockViolations(bigClock))
}

func TestBigClockMeta(t *testing.T) {
	assert.NotEmpty(t, clockViolations(func(s string) []string { return []string{s} }))
	assert.NotEmpty(t, clockViolations(func(s string) []string { return []string{s, s, ""} }))
	assert.NotEmpty(t, clockViolations(func(string) []string { return bigClock("8") }))
}

// approvalViolations is the contract of the MAGI's vote.
func approvalViolations(count func(int, int) int) []string {
	var out []string
	for _, c := range []struct{ done, total, want int }{
		{0, 0, 0}, {5, 0, 0}, {-1, 3, 0}, {0, 3, 0}, {1, 3, 1}, {2, 3, 2}, {3, 3, 3}, {9, 3, 3},
		{5, 6, 2}, {6, 6, 3}, {1, 6, 0}, {1, 1, 3},
	} {
		if count(c.done, c.total) != c.want {
			out = append(out, "wrong count")
		}
	}
	return out
}

func TestMagiApprovals(t *testing.T) {
	assert.Empty(t, approvalViolations(magiApprovals))
}

func TestMagiApprovalsMeta(t *testing.T) {
	assert.NotEmpty(t, approvalViolations(func(d, _ int) int { return d }))
	assert.NotEmpty(t, approvalViolations(func(d, n int) int { return magiApprovals(d+1, n) }))
	assert.NotEmpty(t, approvalViolations(func(int, int) int { return 3 }))
}

var nervContent = panelContent{
	label: "Continue", gloss: "再開", title: "Neon Genesis Evangelion",
	progress: &panelProgress{position: 724, duration: 1440},
	lines:    []string{"Episode 19"}, tip: "a tip",
	keys: []Hint{{Key: "enter", Desc: "resume"}},
}

// frameViolations is the contract of a framed panel: it fits what it is
// given, or is left out whole.
func frameViolations(draw func(*Theme, *panelContent, int, int) string, theme *Theme) []string {
	var out []string
	drawn := 0
	for _, w := range []int{10, minPanelWidth, 36, 50, 80} {
		for _, h := range []int{2, 6, 10, 14, 18, 24, 60} {
			block := draw(theme, &nervContent, w, h)
			if block == "" {
				continue
			}
			drawn++
			lines := strings.Split(ansi.Strip(block), "\n")
			if len(lines) > h {
				out = append(out, "too tall")
			}
			for _, l := range lines {
				if ansi.StringWidth(l) != w {
					out = append(out, "wrong width")
				}
			}
			if !strings.HasPrefix(lines[len(lines)-1], "└") {
				out = append(out, "cut frame")
			}
		}
	}
	if drawn == 0 {
		return []string{"never drawn"}
	}
	full := ansi.Strip(draw(theme, &nervContent, 50, 60))
	for _, want := range []string{"CONTINUE", "TIME REMAINING", "50.3%", "Neon Genesis Evangelion", "resume", "a tip"} {
		if !strings.Contains(full, want) {
			out = append(out, "missing "+want)
		}
	}
	if strings.Contains(full, "SYNCHRO") {
		out = append(out, "a second title inside the panel")
	}
	if strings.Count(full, "CONTINUE") != 1 {
		out = append(out, "heading drawn twice")
	}
	return out
}

func TestNERVPanel(t *testing.T) {
	theme := nervTheme(t)
	assert.Empty(t, frameViolations(nervPanel, &theme))
	assert.Empty(t, frameViolations(fitPanel, &theme), "fitPanel draws it for this theme")
}

func TestNERVPanelMeta(t *testing.T) {
	theme := nervTheme(t)
	mutants := map[string]func(*Theme, *panelContent, int, int) string{
		"nothing":         func(*Theme, *panelContent, int, int) string { return "" },
		"ignores height":  func(th *Theme, c *panelContent, w, _ int) string { return nervPanel(th, c, w, 999) },
		"one column wide": func(th *Theme, c *panelContent, w, h int) string { return nervPanel(th, c, w+1, h) },
		"cut at the bottom": func(th *Theme, c *panelContent, w, h int) string {
			return fitBlock(nervPanel(th, c, w, 999), w, h)
		},
		"no countdown": func(th *Theme, c *panelContent, w, h int) string {
			bare := *c
			bare.progress = nil
			return nervPanel(th, &bare, w, h)
		},
	}
	for name, fn := range mutants {
		assert.NotEmpty(t, frameViolations(fn, &theme), "mutant not caught: "+name)
	}
}

func TestNERVCountdownShowsWhatIsLeft(t *testing.T) {
	theme := nervTheme(t)
	draw := func(pos, dur float64, h int) string {
		return ansi.Strip(nervPanel(&theme, &panelContent{label: "x", progress: &panelProgress{position: pos, duration: dur}}, 50, h))
	}
	assert.Contains(t, draw(0, 0, 40), "--:-- / --:--", "unknown duration")
	assert.NotContains(t, draw(0, 0, 40), "SYNCHRO")
	assert.Contains(t, draw(724, 1440, 7), "11:56", "one line when short")
	big := draw(724, 1440, 40)
	assert.Contains(t, big, strings.TrimRight(bigClock("11:56")[0], " "))
	assert.Contains(t, draw(2000, 1440, 40), "100.0%", "past the end")
	assert.Contains(t, draw(2000, 1440, 7), "00:00")
	long := ansi.Strip(nervPanel(&theme, &panelContent{label: "x", progress: &panelProgress{duration: 36000}}, minPanelWidth, 40))
	assert.Contains(t, long, "10:00:00", "one line when the figures do not fit")
}

// sourcesViolations is the contract of the framed SOURCES panel.
func sourcesViolations(draw func(*Theme, []string, int, int, bool, int, int) string, theme *Theme) []string {
	var out []string
	rows := []string{"AllAnime", "FlixHQ"}
	for _, h := range []int{1, 3, 4, 7, 8, 9, 40} {
		block := ansi.Strip(draw(theme, rows, 2, 3, true, 40, h))
		if block == "" {
			if h >= 4 {
				out = append(out, "left out although it fits")
			}
			continue
		}
		if lipgloss.Height(block) > h {
			out = append(out, "too tall")
		}
		if widest(block) != 40 {
			out = append(out, "wrong width")
		}
	}
	full := ansi.Strip(draw(theme, rows, 2, 3, true, 40, 40))
	for _, want := range []string{"SOURCES", "AllAnime", magiNames[0], magiNames[1], magiNames[2]} {
		if !strings.Contains(full, want) {
			out = append(out, "missing "+want)
		}
	}
	if strings.Count(full, "■") != 2 || strings.Count(full, "□") != 1 {
		out = append(out, "wrong vote")
	}
	if strings.Contains(ansi.Strip(draw(theme, rows, 2, 2, false, 40, 40)), "MAGI") {
		out = append(out, "votes on a screen with nothing running")
	}
	return out
}

func TestNERVSourcesPanel(t *testing.T) {
	theme := nervTheme(t)
	assert.Empty(t, sourcesViolations(nervSourcesPanel, &theme))
}

func TestNERVSourcesPanelMeta(t *testing.T) {
	theme := nervTheme(t)
	mutants := map[string]func(*Theme, []string, int, int, bool, int, int) string{
		"always votes": func(th *Theme, l []string, d, n int, _ bool, w, h int) string {
			return nervSourcesPanel(th, l, d, n, true, w, h)
		},
		"all agree": func(th *Theme, l []string, _, n int, v bool, w, h int) string {
			return nervSourcesPanel(th, l, n, n, v, w, h)
		},
		"ignores height": func(th *Theme, l []string, d, n int, v bool, w, _ int) string {
			return nervSourcesPanel(th, l, d, n, v, w, 999)
		},
		"drops the rows": func(th *Theme, _ []string, d, n int, v bool, w, h int) string {
			return nervSourcesPanel(th, nil, d, n, v, w, h)
		},
	}
	for name, fn := range mutants {
		assert.NotEmpty(t, sourcesViolations(fn, &theme), "mutant not caught: "+name)
	}
}

func TestSourcesPanelUsesTheFrameForNERVOnly(t *testing.T) {
	theme := nervTheme(t)
	rows := []sourcesPanelRow{{Name: "AllAnime", Done: true, Count: 4}}
	draw := func(th *Theme) string {
		return ansi.Strip(renderSourcesPanel(th, rows, nil, 1, 1, 0, true, 44, 40))
	}
	assert.Contains(t, draw(&theme), magiNames[0])
	assert.Equal(t, 1, strings.Count(draw(&theme), "SOURCES"))
	plain := NewTheme(true)
	assert.NotContains(t, draw(&plain), magiNames[0])
}

// boxViolations is the contract of the framed search box: three rows, as the
// standard box, so the screens lay out the same.
func boxViolations(draw func(*Theme, string, int, bool) string, theme *Theme) []string {
	var out []string
	for _, w := range []int{10, 14, 20, 40, 100} {
		for _, focused := range []bool{true, false} {
			block := draw(theme, strings.Repeat("a", 200), w, focused)
			lines := strings.Split(ansi.Strip(block), "\n")
			if len(lines) != lipgloss.Height(renderQueryBox(&Theme{}, "x", w, focused)) {
				out = append(out, "wrong height")
			}
			for _, l := range lines {
				if ansi.StringWidth(l) != w {
					out = append(out, "wrong width")
				}
			}
		}
	}
	text := ansi.Strip(draw(theme, "bocchi", 60, true))
	if !strings.Contains(text, "SEARCH") || !strings.Contains(text, "bocchi") {
		out = append(out, "missing title or text")
	}
	return out
}

func TestNERVQueryBox(t *testing.T) {
	theme := nervTheme(t)
	assert.Empty(t, boxViolations(nervQueryBox, &theme))
	assert.Empty(t, boxViolations(renderQueryBox, &theme))
}

func TestNERVQueryBoxMeta(t *testing.T) {
	theme := nervTheme(t)
	plain := NewTheme(true)
	assert.NotEmpty(t, boxViolations(func(_ *Theme, c string, w int, f bool) string {
		return renderQueryBox(&plain, c, w, f)
	}, &theme), "no title, and the text wraps")
	assert.NotEmpty(t, boxViolations(func(th *Theme, c string, w int, f bool) string {
		return nervQueryBox(th, c, w+1, f)
	}, &theme), "one column wide")
}

func TestNERVSectionAndBrand(t *testing.T) {
	theme := nervTheme(t)
	assert.Contains(t, ansi.Strip(nervSection(&theme, "CONTINUE")), "CONTINUE")
	assert.True(t, strings.HasPrefix(ansi.Strip(nervSection(&theme, "CONTINUE")), "▌"))
	assert.NotContains(t, ansi.Strip(nervSection(&theme, "CONTINUE")), "//")
}

func TestNERVHeaderCarriesNoPlateAndNoAgencyName(t *testing.T) {
	theme := nervTheme(t)
	shell := Shell{Theme: theme, Breadcrumb: "Search", Context: "6 sources on"}
	for _, w := range []int{100, 160} {
		header := ansi.Strip(shell.header(w))
		assert.NotContains(t, header, "PATTERN")
		assert.NotContains(t, header, "NERV")
	}
	for _, w := range []int{20, 40, 60, 99, 100, 160} {
		assert.LessOrEqual(t, ansi.StringWidth(shell.header(w)), w)
	}
	plain := Shell{Theme: NewTheme(true), Breadcrumb: "Search"}
	assert.NotContains(t, ansi.Strip(plain.header(160)), "NERV")
}

// Every screen, not only the home, has to hold the NERV layout at any size,
// and draw ASCII where the console has no face for its lines.
func TestEveryScreenUnderTheNERVLayout(t *testing.T) {
	SetPlain(false)
	t.Cleanup(func() { SetGlyphs(true) })
	theme := nervTheme(t)
	for _, size := range [][2]int{{160, 50}, {120, 31}, {80, 24}, {50, 16}, {30, 10}} {
		for name, render := range everyScreen(&theme, size[0], size[1]) {
			SetGlyphs(true)
			assert.LessOrEqual(t, widest(render()), size[0], "%s at %v", name, size)
			SetGlyphs(false)
			ascii := CurrentTheme()
			without := ansi.Strip(everyScreen(&ascii, size[0], size[1])[name]())
			r, seen := anyFlavorGlyph(without)
			assert.False(t, seen, "%s at %v left %q to draw as a box:\n%s", name, size, string(r), without)
		}
	}
}

// alertInk is the escape sequence that starts the alert color.
func alertInk(theme *Theme) string {
	s := theme.Alert.Render("x")
	ink, _, _ := strings.Cut(s, "x")
	return ink
}

// countdownViolations is the contract of the countdown's color: calm until the
// last tenth of the episode, red from there, and told in words as well.
func countdownViolations(draw func(position float64) string, theme *Theme) []string {
	var out []string
	ink := alertInk(theme)
	for _, calm := range []float64{0, .5, .89} {
		got := draw(calm)
		if strings.Contains(got, ink) {
			out = append(out, "red before the last tenth")
		}
		if !strings.Contains(ansi.Strip(got), "TIME REMAINING") {
			out = append(out, "no label while calm")
		}
	}
	for _, late := range []float64{.9, .95, 1} {
		got := draw(late)
		if !strings.Contains(got, ink) {
			out = append(out, "not red in the last tenth")
		}
		if !strings.Contains(ansi.Strip(got), "EMERGENCY") || strings.Contains(ansi.Strip(got), "TIME REMAINING") {
			out = append(out, "the label does not turn to the emergency")
		}
	}
	return out
}

func countdownAt(theme *Theme) func(float64) string {
	return func(position float64) string {
		id := func(s string) string { return s }
		rows := nervCountdown(theme, &panelProgress{position: position * 1440, duration: 1440}, 40, nervLayout{big: true}, id, id)
		return strings.Join(rows, "\n")
	}
}

func TestNERVCountdownIsRedOnlyInTheLastTenth(t *testing.T) {
	theme := nervTheme(t)
	assert.Empty(t, countdownViolations(countdownAt(&theme), &theme))
}

func TestNERVCountdownMeta(t *testing.T) {
	theme := nervTheme(t)
	draw := countdownAt(&theme)
	assert.NotEmpty(t, countdownViolations(func(p float64) string { return draw(min(p, .5)) }, &theme), "never an emergency")
	assert.NotEmpty(t, countdownViolations(func(p float64) string { return draw(max(p, .95)) }, &theme), "always an emergency")
	assert.NotEmpty(t, countdownViolations(func(p float64) string { return draw(p + .1) }, &theme), "the line drawn too early")
	assert.NotEmpty(t, countdownViolations(func(p float64) string { return draw(p - .1) }, &theme), "the line drawn too late")
}

// captionViolations is the contract of Japanese in the layout: below the
// header, only an episode's title card is written in it. Everything else is a
// caption nobody needed.
func captionViolations(screen string) []string {
	body := strings.SplitN(ansi.Strip(screen), "\n", 2)
	if len(body) < 2 {
		return []string{"no body"}
	}
	text := strings.ReplaceAll(body[1], episodeCard(19), "")
	var out []string
	for _, r := range text {
		if r >= 0x3000 {
			out = append(out, "Japanese caption "+string(r))
			break
		}
	}
	return out
}

func TestJapaneseIsNotACaption(t *testing.T) {
	theme := nervTheme(t)
	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		assert.Empty(t, captionViolations(commandModel(t, size[0], size[1], 2).View().Content), "%v", size)
	}
	assert.Empty(t, captionViolations("header\n"+strings.Join(loadingScreen(&theme, "Show", 3, 100, 26), "\n")))
	assert.Empty(t, captionViolations("header\n"+nervSources(&theme)), "the sources panel")
}

func nervSources(theme *Theme) string {
	return nervSourcesPanel(theme, []string{"one", "two"}, 1, 3, true, 40, 20)
}

func TestJapaneseCaptionMeta(t *testing.T) {
	assert.NotEmpty(t, captionViolations("header\nCONTINUE // 再開"), "a caption")
	assert.NotEmpty(t, captionViolations("header\nSEARCH // 探索"), "another caption")
	assert.NotEmpty(t, captionViolations(""), "nothing")
	assert.Empty(t, captionViolations("header\nCONTINUE // "+episodeCard(19)), "the title card")
}
