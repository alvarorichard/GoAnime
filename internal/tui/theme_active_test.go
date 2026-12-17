package tui

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
)

// These tests change the process theme, so none of them runs in parallel, and
// each puts the globals back when it ends.

func themeFile(name string) string {
	return filepath.Join("cfg", "goanime", "themes", name+".json")
}

func prefFile() string { return filepath.Join("cfg", "goanime", "theme.json") }

// useThemeFS points the theme catalog at an in-memory folder for one test.
func useThemeFS(t *testing.T, fsys *themes.MemFS) *themes.Catalog {
	t.Helper()
	catalogMu.Lock()
	prevCatalog := catalogVal
	catalogMu.Unlock()
	prevName := ActiveThemeName()
	themeMu.Lock()
	prevOverride := themeOverride
	themeMu.Unlock()

	c := themes.NewCatalog(themes.Store{FS: fsys, ConfigDir: func() (string, error) { return "cfg", nil }})
	SetThemeCatalog(c)
	t.Cleanup(func() {
		SetThemeCatalog(prevCatalog)
		activeMu.Lock()
		activeName = prevName
		activeMu.Unlock()
		themeMu.Lock()
		themeOverride = prevOverride
		themeMu.Unlock()
	})
	return c
}

func customThemeJSON(name, accent string) []byte {
	return []byte(`{"name":"` + name + `","base":"nord","colors":{"accent":"` + accent + `"}}`)
}

func TestSetActiveThemeSwitchesTheColors(t *testing.T) {
	fsys := themes.NewMemFS()
	fsys.Files[themeFile("mine")] = customThemeJSON("mine", "#FF0066")
	useThemeFS(t, fsys)
	SetThemeIsDark(true)

	require.NoError(t, SetActiveTheme("goanime"))
	before := CurrentTheme()
	assert.Equal(t, "goanime", ActiveThemeName())

	require.NoError(t, SetActiveTheme("  DrAcUlA "))
	assert.Equal(t, "dracula", ActiveThemeName(), "names are canonical")
	dracula := CurrentTheme()
	assert.NotEqual(t, before.Selected.GetBackground(), dracula.Selected.GetBackground())
	assert.NotEqual(t, NewTheme(true).Text.GetForeground(), dracula.Text.GetForeground())

	// A theme the user wrote reaches the styles through the same path.
	require.NoError(t, SetActiveTheme("mine"))
	mine := CurrentTheme()
	assert.Equal(t, "mine", ActiveThemeDef().Name)
	assert.True(t, ActiveThemeDef().Custom)
	assert.NotEqual(t, dracula.Selected.GetBackground(), mine.Selected.GetBackground())
	r, g, b, _ := mine.Selected.GetBackground().RGBA()
	assert.Equal(t, [3]uint32{0xFFFF, 0, 0x6666}, [3]uint32{r, g, b})

	// An empty name means the default.
	require.NoError(t, SetActiveTheme(""))
	assert.Equal(t, themes.DefaultName, ActiveThemeName())
}

func TestSetActiveThemeRejectsAnUnknownName(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	require.NoError(t, SetActiveTheme("nord"))

	err := SetActiveTheme("nordic")
	require.Error(t, err)
	var nf *ThemeNotFoundError
	require.ErrorAs(t, err, &nf)
	assert.Equal(t, "nordic", nf.Name)
	assert.Contains(t, nf.Available, "nord")
	assert.Contains(t, err.Error(), `unknown theme "nordic"`)
	assert.Equal(t, "nord", ActiveThemeName(), "a failed switch changes nothing")
}

func TestTheDefaultThemeNeverReadsTheDisk(t *testing.T) {
	fsys := themes.NewMemFS()
	boom := errors.New("must not be read")
	fsys.ReadDirErr[filepath.Join("cfg", "goanime", "themes")] = boom
	c := useThemeFS(t, fsys)
	require.ErrorIs(t, c.LoadError(), boom, "the fake folder fails to read")

	require.NoError(t, SetActiveTheme("goanime"))
	assert.Equal(t, themes.DefaultName, ActiveThemeDef().Name)
	assert.Equal(t, NewTheme(true).Primary.GetForeground(), BuildTheme(ptr(mustPalette(true))).Primary.GetForeground())
}

func mustPalette(dark bool) themes.Palette {
	p, _ := themes.Builtin()[0].Palette(dark)
	return p
}

func ptr[T any](v T) *T { return &v }

func TestAThemeThatDisappearsFallsBackToTheDefault(t *testing.T) {
	fsys := themes.NewMemFS()
	fsys.Files[themeFile("mine")] = customThemeJSON("mine", "#FF0066")
	c := useThemeFS(t, fsys)
	require.NoError(t, SetActiveTheme("mine"))

	delete(fsys.Files, themeFile("mine"))
	c.Reload()
	assert.Equal(t, themes.DefaultName, ActiveThemeDef().Name)
	assert.NotPanics(t, func() { _ = CurrentTheme() })
}

func TestThemeIsDarkFollowsTheThemeNotJustTheTerminal(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())

	SetThemeIsDark(false) // a light terminal
	require.NoError(t, SetActiveTheme("goanime"))
	assert.False(t, ThemeIsDark(), "an adaptive theme follows the terminal")
	require.NoError(t, SetActiveTheme("dracula"))
	assert.True(t, ThemeIsDark(), "a dark-only theme stays dark on a light terminal")
	require.NoError(t, SetActiveTheme("solarized-light"))
	SetThemeIsDark(true) // a dark terminal
	assert.False(t, ThemeIsDark(), "a light-only theme stays light on a dark terminal")
	require.NoError(t, SetActiveTheme("goanime"))
	assert.True(t, ThemeIsDark())
}

func TestPlainModeKeepsReverseVideoWhateverTheTheme(t *testing.T) {
	useThemeFS(t, themes.NewMemFS())
	SetPlain(true)
	t.Cleanup(func() { plainMu.Lock(); plainOverride = nil; plainMu.Unlock() })
	require.NoError(t, SetActiveTheme("dracula"))
	th := CurrentTheme()
	assert.True(t, th.Selected.GetReverse())
	assert.True(t, th.FilterMatch.GetUnderline())
}

func TestResolveThemeName(t *testing.T) {
	for _, tc := range []struct {
		env  []string
		want string
	}{
		{nil, ""},
		{[]string{"GOANIME_THEME=nord"}, "nord"},
		{[]string{"HOME=/x", "GOANIME_THEME=  Nord "}, "nord"},
		{[]string{"GOANIME_THEME=light"}, ""},
		{[]string{"GOANIME_THEME=DARK"}, ""},
		{[]string{"GOANIME_THEME=auto"}, ""},
		{[]string{"GOANIME_THEME="}, ""},
		{[]string{"OTHER_GOANIME_THEME=nord"}, ""},
	} {
		assert.Equal(t, tc.want, ResolveThemeName(tc.env), tc.env)
	}
}

// chooseCases is shared by the unit test and the metatest of ChooseTheme.
var chooseCases = []struct {
	name       string
	env, saved string
	known      []string
	want       string
	notes      int
}{
	{"nothing chosen", "", "", nil, "goanime", 0},
	{"saved wins over the default", "", "nord", []string{"nord"}, "nord", 0},
	{"environment wins over saved", "dracula", "nord", []string{"nord", "dracula"}, "dracula", 0},
	{"unknown environment falls to saved", "nope", "nord", []string{"nord"}, "nord", 1},
	{"unknown saved falls to the default", "", "gone", nil, "goanime", 1},
	{"both unknown", "a", "b", nil, "goanime", 2},
	{"the default needs no lookup", "goanime", "", nil, "goanime", 0},
	{"saved default beats nothing", "", "goanime", nil, "goanime", 0},
}

type chooseFn func(env, saved string, exists func(string) bool) (string, []string)

func chooseViolations(fn chooseFn) []string {
	var out []string
	for _, tc := range chooseCases {
		known := map[string]bool{}
		for _, k := range tc.known {
			known[k] = true
		}
		got, notes := fn(tc.env, tc.saved, func(n string) bool { return known[n] })
		if got != tc.want {
			out = append(out, tc.name+": chose "+got)
		}
		if len(notes) != tc.notes {
			out = append(out, tc.name+": wrong number of notes")
		}
	}
	return out
}

func TestChooseTheme(t *testing.T) {
	assert.Empty(t, chooseViolations(ChooseTheme))
	_, notes := ChooseTheme("nope", "", func(string) bool { return false })
	require.Len(t, notes, 1)
	assert.Contains(t, notes[0], "GOANIME_THEME")
	assert.Contains(t, notes[0], `"nope"`)
	_, notes = ChooseTheme("", "gone", func(string) bool { return false })
	assert.Contains(t, notes[0], "saved theme")
}

func TestChooseThemeMeta(t *testing.T) {
	mutants := map[string]chooseFn{
		"saved over environment": func(env, saved string, ok func(string) bool) (string, []string) {
			return ChooseTheme(saved, env, ok)
		},
		"never checks existence": func(env, saved string, _ func(string) bool) (string, []string) {
			return ChooseTheme(env, saved, func(string) bool { return true })
		},
		"always the default": func(string, string, func(string) bool) (string, []string) {
			return themes.DefaultName, nil
		},
		"silent": func(env, saved string, ok func(string) bool) (string, []string) {
			name, _ := ChooseTheme(env, saved, ok)
			return name, nil
		},
		"stops at the first unknown": func(env, saved string, ok func(string) bool) (string, []string) {
			if env != "" && env != themes.DefaultName && !ok(env) {
				return themes.DefaultName, []string{"unknown"}
			}
			return ChooseTheme(env, saved, ok)
		},
	}
	for name, fn := range mutants {
		assert.NotEmpty(t, chooseViolations(fn), "mutant not caught: "+name)
	}
}

func TestLoadThemeAtStartup(t *testing.T) {
	fsys := themes.NewMemFS()
	fsys.Files[themeFile("mine")] = customThemeJSON("mine", "#FF0066")
	fsys.Files[themeFile("broken")] = []byte("{")
	c := useThemeFS(t, fsys)

	// Nothing saved: the default, and the broken file is reported.
	warnings := loadThemeWith(nil, c)
	assert.Equal(t, themes.DefaultName, ActiveThemeName())
	require.Len(t, warnings, 1)
	assert.Contains(t, warnings[0], "theme file ignored")
	assert.Contains(t, warnings[0], "broken.json")

	// A saved choice applies.
	require.NoError(t, c.Store().SavePreference("mine"))
	assert.Len(t, loadThemeWith(nil, c), 1)
	assert.Equal(t, "mine", ActiveThemeName())

	// The environment outranks the saved choice.
	loadThemeWith([]string{"GOANIME_THEME=dracula"}, c)
	assert.Equal(t, "dracula", ActiveThemeName())

	// GOANIME_THEME=light is a terminal brightness, not a theme name.
	loadThemeWith([]string{"GOANIME_THEME=light"}, c)
	assert.Equal(t, "mine", ActiveThemeName())

	// A saved theme that was deleted falls back and says so.
	delete(fsys.Files, themeFile("mine"))
	c.Reload()
	warnings = loadThemeWith(nil, c)
	assert.Equal(t, themes.DefaultName, ActiveThemeName())
	assert.True(t, containsAny(warnings, `"mine" was not found`), warnings)

	// A damaged preference file is reported, never fatal.
	fsys.Files[prefFile()] = []byte("{")
	warnings = loadThemeWith(nil, c)
	assert.Equal(t, themes.DefaultName, ActiveThemeName())
	assert.True(t, containsAny(warnings, "is not valid"), warnings)

	// A themes folder that cannot be read is reported too.
	fsys.ReadDirErr[filepath.Join("cfg", "goanime", "themes")] = errors.New("denied")
	c.Reload()
	assert.True(t, containsAny(loadThemeWith(nil, c), "denied"))
}

func containsAny(lines []string, sub string) bool {
	for _, l := range lines {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

func TestThemeCatalogIsBuiltOnDemand(t *testing.T) {
	catalogMu.Lock()
	prev := catalogVal
	catalogVal = nil
	catalogMu.Unlock()
	t.Cleanup(func() { SetThemeCatalog(prev) })

	c := ThemeCatalog()
	require.NotNil(t, c)
	assert.Same(t, c, ThemeCatalog(), "built once")
	assert.NotEmpty(t, c.All())
	assert.Contains(t, themeNames(c), "nord")
}
