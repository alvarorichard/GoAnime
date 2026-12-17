package tui

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
)

// ruleViolations is the contract of the two rules around the body.
func classicRuleViolations(header, footer func(*Theme, int) string, theme *Theme) []string {
	var out []string
	for _, w := range []int{1, 10, classicNervRuleMinWidth - 1, classicNervRuleMinWidth, 30, 40, 80, 200} {
		top, bottom := ansi.Strip(header(theme, w)), ansi.Strip(footer(theme, w))
		if ansi.StringWidth(top) != w || ansi.StringWidth(bottom) != w {
			out = append(out, "wrong width")
		}
		if strings.Contains(top, "╱") != (w >= classicNervRuleMinWidth) {
			out = append(out, "stripes at the wrong widths")
		}
	}
	top := ansi.Strip(header(theme, 80))
	if !strings.HasPrefix(top, "╱") || !strings.HasSuffix(top, "╱") || !strings.Contains(top, magiLabel) {
		out = append(out, "stripes must frame the MAGI title")
	}
	if strings.Count(top, "╱") > 28 {
		out = append(out, "stripes crowd out the rule")
	}
	if !strings.Contains(ansi.Strip(footer(theme, 80)), dogmaLabel) {
		out = append(out, "footer is not signed")
	}
	return out
}

func TestClassicNERVRules(t *testing.T) {
	theme := classicTheme(t)
	assert.Empty(t, classicRuleViolations(nervHeaderRule, classicNervFooterRule, &theme))
}

func TestClassicNERVRulesMeta(t *testing.T) {
	theme := classicTheme(t)
	line := func(_ *Theme, w int) string { return strings.Repeat("─", w) }
	assert.NotEmpty(t, classicRuleViolations(line, classicNervFooterRule, &theme), "header without stripes")
	assert.NotEmpty(t, classicRuleViolations(nervHeaderRule, line, &theme), "unsigned footer")
	short := func(th *Theme, w int) string { return ansi.Truncate(nervHeaderRule(th, w), w-1, "") }
	assert.NotEmpty(t, classicRuleViolations(short, classicNervFooterRule, &theme), "one column short")
}

// frameViolations is the contract of a framed panel: it fits what it is
// given, or is left out whole.
func classicFrameViolations(draw func(*Theme, *panelContent, int, int) string, theme *Theme) []string {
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
			if !strings.HasPrefix(lines[len(lines)-1], "┗") {
				out = append(out, "cut frame")
			}
		}
	}
	if drawn == 0 {
		return []string{"never drawn"}
	}
	full := ansi.Strip(draw(theme, &nervContent, 50, 60))
	for _, want := range []string{"CONTINUE", "TIME REMAINING", "SYNCHRO RATIO", "50.3%", "Neon Genesis Evangelion", "resume", "a tip"} {
		if !strings.Contains(full, want) {
			out = append(out, "missing "+want)
		}
	}
	if strings.Count(full, "CONTINUE") != 1 {
		out = append(out, "heading drawn twice")
	}
	return out
}

// boxViolations is the contract of the framed search box: three rows, as the
// standard box, so the screens lay out the same.
func classicBoxViolations(draw func(*Theme, string, int, bool) string, theme *Theme) []string {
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
	if !strings.Contains(text, "MAGI SEARCH") || !strings.Contains(text, "bocchi") {
		out = append(out, "missing title or text")
	}
	return out
}

func TestClassicNERVSectionAndBrand(t *testing.T) {
	theme := classicTheme(t)
	assert.Contains(t, ansi.Strip(classicNervSection(&theme, "CONTINUE", "再開")), "CONTINUE")
	assert.True(t, strings.HasPrefix(ansi.Strip(classicNervSection(&theme, "CONTINUE", "")), "▌"))
	assert.NotContains(t, ansi.Strip(classicNervSection(&theme, "CONTINUE", "")), "//")
	assert.Equal(t, "特務機關 NERV", nervBrand(true))
	assert.Equal(t, "NERV", nervBrand(false))
}

func TestNERVHeaderShowsThePlateOnWideTerminalsOnly(t *testing.T) {
	theme := classicTheme(t)
	shell := Shell{Theme: theme, Breadcrumb: "Search", Context: "6 sources on"}
	wide := ansi.Strip(shell.header(nervPlateMinCol))
	assert.Contains(t, wide, patternPlate)
	assert.Contains(t, wide, "NERV")
	assert.NotContains(t, ansi.Strip(shell.header(nervPlateMinCol-1)), patternPlate)
	for _, w := range []int{20, 40, 60, 99, 100, 160} {
		assert.LessOrEqual(t, ansi.StringWidth(shell.header(w)), w)
	}
	plain := Shell{Theme: NewTheme(true), Breadcrumb: "Search"}
	assert.NotContains(t, ansi.Strip(plain.header(160)), "NERV")
}
