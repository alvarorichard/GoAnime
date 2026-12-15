package handlers

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/util"
)

func themeDirFor() string          { return filepath.Join("cfg", "goanime", "themes") }
func themeFileFor(n string) string { return filepath.Join(themeDirFor(), n+".json") }
func prefFileFor() string          { return filepath.Join("cfg", "goanime", "theme.json") }

func themeCatalogOn(fsys *themes.MemFS) *themes.Catalog {
	return themes.NewCatalog(themes.Store{FS: fsys, ConfigDir: func() (string, error) { return "cfg", nil }})
}

const mineJSON = `{"name":"mine","description":"my own","base":"nord","colors":{"accent":"#FF0066"}}`

func TestRunThemeRefusesWithoutARequest(t *testing.T) {
	err := runTheme(nil, themeCatalogOn(themes.NewMemFS()), "goanime", &bytes.Buffer{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--list-themes")
	err = runTheme(&util.ThemeRequest{Action: 99}, themeCatalogOn(themes.NewMemFS()), "goanime", &bytes.Buffer{})
	assert.Error(t, err)
}

// listViolations is the contract of the --list-themes output.
func listViolations(fn func(*themes.Catalog, string, *bytes.Buffer) error) []string {
	fsys := themes.NewMemFS()
	fsys.Files[themeFileFor("mine")] = []byte(mineJSON)
	fsys.Files[themeFileFor("loud")] = []byte(`{"base":"nord","colors":{"text":"#2E3441"}}`)
	fsys.Files[themeFileFor("broken")] = []byte("{")
	c := themeCatalogOn(fsys)
	var out bytes.Buffer
	if err := fn(c, "mine", &out); err != nil {
		return []string{"error: " + err.Error()}
	}
	text := out.String()
	var v []string
	check := func(ok bool, what string) {
		if !ok {
			v = append(v, what)
		}
	}
	check(strings.Contains(text, "NAME") && strings.Contains(text, "KIND") && strings.Contains(text, "VARIANT"), "no header")
	for _, name := range themes.BuiltinNames() {
		check(strings.Contains(text, name), "missing "+name)
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "mine") && strings.Contains(line, "custom") {
			check(strings.HasPrefix(line, "* "), "the theme in use is not marked")
			check(strings.Contains(line, "my own"), "no description")
		}
		if strings.Contains(line, "nord") && strings.Contains(line, "built-in") {
			check(strings.HasPrefix(line, "  "), "a theme not in use is marked")
		}
	}
	check(strings.Contains(text, "warning: theme loud: text on background"), "no contrast warning")
	check(strings.Contains(text, "ignored: ") && strings.Contains(text, "broken.json"), "no ignored file")
	check(strings.Contains(text, themeDirFor()), "no themes folder")
	check(strings.Contains(text, "--new-theme"), "no hint to create")
	check(strings.Contains(text, "auto"), "no variant column")
	return v
}

func TestListThemes(t *testing.T) {
	assert.Empty(t, listViolations(func(c *themes.Catalog, a string, out *bytes.Buffer) error { return listThemes(c, a, out) }))
}

func TestListThemesMeta(t *testing.T) {
	mutants := map[string]func(*themes.Catalog, string, *bytes.Buffer) error{
		"no active mark": func(c *themes.Catalog, a string, out *bytes.Buffer) error {
			return listThemes(c, "nothing", out)
		},
		"every row marked": func(c *themes.Catalog, a string, out *bytes.Buffer) error {
			var inner bytes.Buffer
			err := listThemes(c, a, &inner)
			out.WriteString(strings.ReplaceAll(inner.String(), "\n  ", "\n* "))
			return err
		},
		"problems dropped": func(c *themes.Catalog, a string, out *bytes.Buffer) error {
			var inner bytes.Buffer
			err := listThemes(c, a, &inner)
			out.WriteString(strings.ReplaceAll(inner.String(), "ignored: ", ""))
			return err
		},
		"warnings dropped": func(c *themes.Catalog, a string, out *bytes.Buffer) error {
			var inner bytes.Buffer
			err := listThemes(c, a, &inner)
			out.WriteString(strings.ReplaceAll(inner.String(), "warning: ", ""))
			return err
		},
		"folder not shown": func(c *themes.Catalog, a string, out *bytes.Buffer) error {
			var inner bytes.Buffer
			err := listThemes(c, a, &inner)
			out.WriteString(strings.ReplaceAll(inner.String(), themeDirFor(), "?"))
			return err
		},
		"fails": func(*themes.Catalog, string, *bytes.Buffer) error { return errors.New("boom") },
		"custom themes left out": func(c *themes.Catalog, a string, out *bytes.Buffer) error {
			return listThemes(themeCatalogOn(themes.NewMemFS()), a, out)
		},
	}
	for name, fn := range mutants {
		assert.NotEmpty(t, listViolations(fn), "mutant not caught: "+name)
	}
}

func TestListThemesReportsAFolderThatCannotBeRead(t *testing.T) {
	fsys := themes.NewMemFS()
	fsys.ReadDirErr[themeDirFor()] = errors.New("permission denied")
	var out bytes.Buffer
	require.NoError(t, listThemes(themeCatalogOn(fsys), "goanime", &out))
	assert.Contains(t, out.String(), "ignored: ")
	assert.Contains(t, out.String(), "permission denied")
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("closed pipe") }

func TestListThemesSurfacesAWriteError(t *testing.T) {
	assert.Error(t, listThemes(themeCatalogOn(themes.NewMemFS()), "goanime", failingWriter{}))
}

func TestSetThemeSavesTheChoice(t *testing.T) {
	t.Setenv("GOANIME_THEME", "")
	fsys := themes.NewMemFS()
	fsys.Files[themeFileFor("mine")] = []byte(mineJSON)
	c := themeCatalogOn(fsys)
	var out bytes.Buffer

	require.NoError(t, runTheme(&util.ThemeRequest{Action: util.ThemeSet, Name: "  NORD "}, c, "goanime", &out))
	assert.Contains(t, out.String(), "Theme nord saved")
	assert.Contains(t, string(fsys.Files[prefFileFor()]), `"nord"`)

	out.Reset()
	require.NoError(t, runTheme(&util.ThemeRequest{Action: util.ThemeSet, Name: "mine"}, c, "goanime", &out))
	assert.Contains(t, string(fsys.Files[prefFileFor()]), `"mine"`, "your own theme can be the default")

	out.Reset()
	require.NoError(t, runTheme(&util.ThemeRequest{Action: util.ThemeSet, Name: "goanime"}, c, "mine", &out))
	assert.Contains(t, string(fsys.Files[prefFileFor()]), `"goanime"`)
}

func TestSetThemeRefusesWhatDoesNotExist(t *testing.T) {
	fsys := themes.NewMemFS()
	var out bytes.Buffer
	err := runTheme(&util.ThemeRequest{Action: util.ThemeSet, Name: "nordic"}, themeCatalogOn(fsys), "goanime", &out)
	var nf *tui.ThemeNotFoundError
	require.ErrorAs(t, err, &nf)
	assert.Contains(t, nf.Available, "nord")
	assert.Empty(t, fsys.Writes, "nothing was written")
	assert.Empty(t, out.String())
}

func TestSetThemeReportsAFailedSave(t *testing.T) {
	fsys := themes.NewMemFS()
	fsys.WriteErr[prefFileFor()] = errors.New("read-only")
	err := runTheme(&util.ThemeRequest{Action: util.ThemeSet, Name: "nord"}, themeCatalogOn(fsys), "goanime", &bytes.Buffer{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read-only")
}

func TestSetThemeWarnsWhenTheEnvironmentWins(t *testing.T) {
	t.Setenv("GOANIME_THEME", "dracula")
	var out bytes.Buffer
	require.NoError(t, runTheme(&util.ThemeRequest{Action: util.ThemeSet, Name: "nord"}, themeCatalogOn(themes.NewMemFS()), "goanime", &out))
	assert.Contains(t, out.String(), "GOANIME_THEME=dracula is set and wins")

	out.Reset()
	t.Setenv("GOANIME_THEME", "nord")
	require.NoError(t, runTheme(&util.ThemeRequest{Action: util.ThemeSet, Name: "nord"}, themeCatalogOn(themes.NewMemFS()), "goanime", &out))
	assert.NotContains(t, out.String(), "wins", "the same theme needs no warning")

	out.Reset()
	t.Setenv("GOANIME_THEME", "light") // a brightness, not a theme
	require.NoError(t, runTheme(&util.ThemeRequest{Action: util.ThemeSet, Name: "nord"}, themeCatalogOn(themes.NewMemFS()), "goanime", &out))
	assert.NotContains(t, out.String(), "wins")
}

func TestNewThemeWritesAFileToEdit(t *testing.T) {
	fsys := themes.NewMemFS()
	c := themeCatalogOn(fsys)
	var out bytes.Buffer

	require.NoError(t, runTheme(&util.ThemeRequest{Action: util.ThemeNew, Name: " Sunset ", Base: "dracula"}, c, "goanime", &out))
	data := fsys.Files[themeFileFor("sunset")]
	require.NotEmpty(t, data)
	def, err := themes.ParseFile(data, "sunset")
	require.NoError(t, err, string(data))
	assert.Equal(t, "sunset", def.Name)
	got, _ := def.Palette(true)
	want, _ := themes.Builtin()[2].Palette(true)
	assert.Equal(t, want, got, "the copy starts identical to its base")
	assert.Contains(t, string(data), `"base": "dracula"`)
	assert.Contains(t, out.String(), themeFileFor("sunset"))
	assert.Contains(t, out.String(), "--theme sunset")
	assert.Contains(t, out.String(), "F3")

	// Without a base the theme in use is the start.
	out.Reset()
	require.NoError(t, runTheme(&util.ThemeRequest{Action: util.ThemeNew, Name: "second"}, c, "nord", &out))
	assert.Contains(t, string(fsys.Files[themeFileFor("second")]), `"base": "nord"`)

	// A custom theme is copied whole, not named as a base.
	c.Reload()
	out.Reset()
	require.NoError(t, runTheme(&util.ThemeRequest{Action: util.ThemeNew, Name: "third", Base: "sunset"}, c, "goanime", &out))
	assert.NotContains(t, string(fsys.Files[themeFileFor("third")]), `"base"`)
	_, err = themes.ParseFile(fsys.Files[themeFileFor("third")], "third")
	assert.NoError(t, err)
}

func TestNewThemeFailures(t *testing.T) {
	fsys := themes.NewMemFS()
	c := themeCatalogOn(fsys)
	run := func(name, base string) error {
		return runTheme(&util.ThemeRequest{Action: util.ThemeNew, Name: name, Base: base}, c, "goanime", &bytes.Buffer{})
	}

	assert.Error(t, run("Bad Name", ""), "invalid name")
	assert.Error(t, run("dark", ""), "reserved name")
	assert.Error(t, run("nord", ""), "built-in name")
	var nf *tui.ThemeNotFoundError
	require.ErrorAs(t, run("fine", "nordic"), &nf)
	assert.Empty(t, fsys.Writes)

	require.NoError(t, run("taken", ""))
	err := run("taken", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")

	fsys.WriteErr[themeFileFor("full")] = errors.New("disk full")
	assert.Error(t, run("full", ""))
}

func TestHandleThemeRequestUsesTheProcessCatalog(t *testing.T) {
	fsys := themes.NewMemFS()
	c := themeCatalogOn(fsys)
	tui.SetThemeCatalog(c)
	t.Cleanup(func() { tui.SetThemeCatalog(nil); util.GlobalThemeRequest = nil })

	util.GlobalThemeRequest = &util.ThemeRequest{Action: util.ThemeSet, Name: "gruvbox"}
	require.NoError(t, HandleThemeRequest())
	assert.Contains(t, string(fsys.Files[prefFileFor()]), "gruvbox")

	util.GlobalThemeRequest = nil
	assert.Error(t, HandleThemeRequest())
}

func TestVariantLabel(t *testing.T) {
	byName := map[string]string{}
	for _, d := range themes.Builtin() {
		byName[d.Name] = variantLabel(d)
	}
	assert.Equal(t, "auto", byName["goanime"])
	assert.Equal(t, "dark", byName["dracula"])
	assert.Equal(t, "light", byName["solarized-light"])
}
