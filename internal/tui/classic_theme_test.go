package tui

import (
	"strings"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The Evangelion themes come in two layouts: the quiet one and the original,
// which keeps the stripes, the monitor frame, the launch sequence and the
// captions. Choosing a theme chooses the layout.

var classicThemes = []string{"evangelion-classic", "evangelion-01-classic", "evangelion-02-classic"}
var quietThemes = []string{"evangelion", "evangelion-unit01", "evangelion-unit02"}

func themeNamed(t *testing.T, name string) Theme {
	t.Helper()
	useThemeFS(t, themes.NewMemFS())
	SetThemeIsDark(true)
	require.NoError(t, SetActiveTheme(name))
	return CurrentTheme()
}

func TestTheOriginalLayoutIsAThemeOfItsOwn(t *testing.T) {
	for _, name := range classicThemes {
		theme := themeNamed(t, name)
		assert.True(t, theme.NERV && theme.Classic, name)
		assert.Equal(t, theme.Primary.GetForeground(), theme.NERVBorder.GetForeground(), name+": frames in the accent")
	}
	for _, name := range quietThemes {
		theme := themeNamed(t, name)
		assert.True(t, theme.NERV, name)
		assert.False(t, theme.Classic, name)
	}
	assert.False(t, themeNamed(t, "goanime").Classic)
}

func TestClassicThemesPairWithTheQuietOnes(t *testing.T) {
	for i, name := range classicThemes {
		quiet, classic := builtinDef(quietThemes[i]), builtinDef(name)
		assert.Equal(t, themes.DecorNERVClassic, classic.Decor, name)
		assert.Equal(t, quiet.Dark.Primary, classic.Dark.Primary, name+": same unit, same accent")
		assert.NotEqual(t, quiet.Dark.PanelLabel, classic.Dark.PanelLabel, name+": the original keeps its second color")
	}
}

func builtinDef(name string) themes.Def {
	for _, d := range themes.Builtin() {
		if d.Name == name {
			return d
		}
	}
	panic("no built-in theme " + name)
}

// layoutMarks renders what only one layout draws: the plate and brand in the
// header, the launch steps while loading.
func layoutMarks(theme *Theme) (header, loading string) {
	shell := Shell{Theme: *theme, Width: 130, Height: 40, Context: "x"}
	header = ansi.Strip(shell.Render("body", nil))
	loading = ansi.Strip(strings.Join(loadingScreen(theme, "Title", 3, 100, 40), "\n"))
	return header, loading
}

type layoutFn func(*Theme) (header, loading string)

// layoutViolations is the contract of the choice: each layout draws its own
// marks and none of the other's.
func layoutViolations(fn layoutFn) []string {
	var out []string
	check := func(name string, classic bool) {
		theme := themeNamedNoT(name)
		header, loading := fn(&theme)
		has := func(text string, words ...string) bool {
			for _, w := range words {
				if !strings.Contains(text, w) {
					return false
				}
			}
			return true
		}
		if classic != has(header, patternPlate) {
			out = append(out, name+": header and monitor")
		}
		if classic != has(loading, "ENTRY PLUG INSERTED") {
			out = append(out, name+": launch steps")
		}
	}
	for _, name := range classicThemes {
		check(name, true)
	}
	for _, name := range quietThemes {
		check(name, false)
	}
	return out
}

// themeNamedNoT builds a theme without a testing.T, for the mutants.
func themeNamedNoT(name string) Theme {
	def := builtinDef(name)
	palette, _ := def.Palette(true)
	t := BuildTheme(&palette)
	t.NERV = true
	t.Classic = def.Decor == themes.DecorNERVClassic
	return t
}

func TestEachLayoutDrawsItsOwnMarks(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	SetThemeIsDark(true)
	assert.Empty(t, layoutViolations(layoutMarks))
}

func TestEachLayoutDrawsItsOwnMarksMeta(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	SetThemeIsDark(true)
	mutants := map[string]layoutFn{
		"always-quiet": func(th *Theme) (string, string) {
			q := *th
			q.Classic = false
			return layoutMarks(&q)
		},
		"always-classic": func(th *Theme) (string, string) {
			c := *th
			c.Classic = true
			return layoutMarks(&c)
		},
		"loading-only": func(th *Theme) (string, string) {
			h, l := layoutMarks(th)
			if th.Classic {
				return "", l
			}
			return h, l
		},
	}
	for name, fn := range mutants {
		assert.NotEmpty(t, layoutViolations(fn), name+" must be caught")
	}
}

// The original layout keeps the contracts it was built with.
func TestClassicContracts(t *testing.T) {
	theme := classicTheme(t)
	assert.Empty(t, classicLoadingViolations(loadingScreen, &theme), "loading, through the dispatch")
	assert.Empty(t, classicLoadingViolations(classicLoadingScreen, &theme))
	assert.Empty(t, classicWipeViolations(nervWipe, &theme), "wipe, through the dispatch")
	assert.Empty(t, classicFrameViolations(nervPanel, &theme), "the framed panel")
	assert.Empty(t, classicBoxViolations(nervQueryBox, &theme), "the search box")
}

func TestClassicContractsMeta(t *testing.T) {
	theme := classicTheme(t)
	quiet := theme
	quiet.Classic = false
	assert.NotEmpty(t, classicLoadingViolations(func(_ *Theme, title string, f, w, h int) []string {
		return loadingScreen(&quiet, title, f, w, h)
	}, &theme), "the quiet loading screen is not the original")
	assert.NotEmpty(t, classicWipeViolations(func(_ *Theme, c string, _, w, h int) string { return c }, &theme), "no wipe")
	assert.NotEmpty(t, classicWipeViolations(func(th *Theme, c string, _, w, h int) string { return nervWipe(th, c, 1, w, h) }, &theme), "stuck on the first step")
	assert.NotEmpty(t, classicBoxViolations(func(th *Theme, c string, w int, f bool) string { return nervQueryBox(th, c, w+3, f) }, &theme), "too wide")
}

func TestSeriesBriefingFollowsTheLayout(t *testing.T) {
	classic, quiet := classicTheme(t), nervTheme(t)
	args := func(th *Theme) string {
		return seriesBriefing(th, "Show", "Source", "Sub", 12, true, 100)
	}
	assert.Equal(t, classicSeriesBriefing(&classic, "Show", "Source", "Sub", 12, true, 100), args(&classic))
	assert.NotEqual(t, args(&classic), args(&quiet), "the two layouts differ")
}

func TestSeriesBriefingFollowsTheLayoutMeta(t *testing.T) {
	classic := classicTheme(t)
	quiet := classic
	quiet.Classic = false
	assert.NotEqual(t, classicSeriesBriefing(&classic, "Show", "Source", "Sub", 12, true, 100),
		seriesBriefing(&quiet, "Show", "Source", "Sub", 12, true, 100), "a briefing that ignores the layout is caught")
}
