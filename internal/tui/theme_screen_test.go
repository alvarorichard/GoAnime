package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
)

// fakeThemes is a themeHost that records what the screen asks of it.
type fakeThemes struct {
	defs     []themes.Def
	active   string
	applied  []string
	saved    []string
	reloads  int
	created  []string
	problems []themes.Problem

	applyErr  error
	saveErr   error
	createErr error
	// createName is what Create reports; its theme is appended to defs on
	// Reload, like the real catalog picking the new file up.
	createName string
	pending    []themes.Def
}

func namedDef(name string, custom bool) themes.Def {
	p := themes.Builtin()[2].Dark
	return themes.Def{Name: name, Description: "the " + name + " theme", Custom: custom, Dark: p}
}

func newFakeThemes(names ...string) *fakeThemes {
	f := &fakeThemes{active: names[0]}
	for _, n := range names {
		f.defs = append(f.defs, namedDef(n, false))
	}
	return f
}

func (f *fakeThemes) host() themeHost {
	return themeHost{
		List:   func() []themes.Def { return f.defs },
		Active: func() string { return f.active },
		Apply: func(name string) error {
			f.applied = append(f.applied, name)
			if f.applyErr != nil {
				return f.applyErr
			}
			f.active = name
			return nil
		},
		Save: func(name string) error {
			f.saved = append(f.saved, name)
			return f.saveErr
		},
		Reload: func() {
			f.reloads++
			f.defs = append(f.defs, f.pending...)
			f.pending = nil
		},
		Create: func(def themes.Def, _ bool) (string, string, error) {
			f.created = append(f.created, def.Name)
			if f.createErr != nil {
				return "", "", f.createErr
			}
			f.pending = append(f.pending, namedDef(f.createName, true))
			return f.createName, "/themes", nil
		},
		Problems: func() []themes.Problem { return f.problems },
	}
}

func themePanelFor(f *fakeThemes) *themePanel {
	th := NewTheme(true)
	return newThemePanel(&th, f.host())
}

func keyMsg(name string) tea.KeyPressMsg {
	switch name {
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "pgup":
		return tea.KeyPressMsg{Code: tea.KeyPgUp}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	case "f3":
		return tea.KeyPressMsg{Code: tea.KeyF3}
	case "ctrl+t":
		return tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	r := []rune(name)
	return tea.KeyPressMsg{Code: r[0], Text: name}
}

func TestThemeKeysAreTheDocumentedOnes(t *testing.T) {
	assert.Equal(t, "f3", themeKey)
	assert.Equal(t, "ctrl+t", themeKeyAlias)
	assert.True(t, isThemeKey(keyMsg("f3").String()))
	assert.True(t, isThemeKey(keyMsg("ctrl+t").String()))
	assert.False(t, isThemeKey("f2"))
	assert.False(t, isThemeKey("t"))
}

func TestThemePanelOpensOnTheThemeInUse(t *testing.T) {
	f := newFakeThemes("goanime", "dracula", "nord")
	f.active = "nord"
	p := themePanelFor(f)
	assert.Equal(t, 2, p.cursor)
	assert.Equal(t, "nord", p.original)
	assert.Empty(t, f.applied, "opening changes nothing")

	f.active = "gone" // not in the list: the highlight starts at the top
	assert.Equal(t, 0, themePanelFor(f).cursor)
}

func TestMovingAppliesEachThemeAsTheHighlightLands(t *testing.T) {
	f := newFakeThemes("goanime", "dracula", "nord", "gruvbox")
	p := themePanelFor(f)

	res := p.update(keyMsg("down"))
	assert.True(t, res.changed)
	assert.False(t, res.closed)
	assert.Equal(t, []string{"dracula"}, f.applied)
	p.update(keyMsg("j"))
	p.update(keyMsg("down"))
	assert.Equal(t, []string{"dracula", "nord", "gruvbox"}, f.applied)

	// At the end there is nothing to move to, so nothing is applied again.
	res = p.update(keyMsg("down"))
	assert.False(t, res.changed)
	assert.Len(t, f.applied, 3)

	p.update(keyMsg("up"))
	p.update(keyMsg("k"))
	assert.Equal(t, "dracula", f.applied[len(f.applied)-1])
	assert.Equal(t, 1, p.cursor)

	p.update(keyMsg("home"))
	assert.Equal(t, 0, p.cursor)
	p.update(keyMsg("end"))
	assert.Equal(t, 3, p.cursor)
	p.update(keyMsg("g"))
	assert.Equal(t, 0, p.cursor)
	p.update(keyMsg("G"))
	assert.Equal(t, 3, p.cursor)
	p.update(keyMsg("pgup"))
	assert.Equal(t, 0, p.cursor, "a page never runs past the start")
	p.update(keyMsg("pgdown"))
	assert.Equal(t, 3, p.cursor, "or the end")
	assert.Equal(t, "gruvbox", f.active)
}

func TestEscapeGoesBackToTheThemeFromBefore(t *testing.T) {
	for _, key := range []string{"esc", "q"} {
		f := newFakeThemes("goanime", "dracula", "nord")
		p := themePanelFor(f)
		p.update(keyMsg("down"))
		p.update(keyMsg("down"))
		require.Equal(t, "nord", f.active)

		res := p.update(keyMsg(key))
		assert.True(t, res.closed, key)
		assert.True(t, res.changed, key+": the colors went back")
		assert.Equal(t, "goanime", f.active, key)
		assert.Empty(t, f.saved, key+": nothing is saved")
		assert.Empty(t, res.message)
	}

	// Closing without having moved leaves the theme alone.
	f := newFakeThemes("goanime", "dracula")
	p := themePanelFor(f)
	res := p.update(keyMsg("esc"))
	assert.True(t, res.closed)
	assert.False(t, res.changed)
	assert.Empty(t, f.applied)
}

func TestEnterKeepsAndSavesTheHighlightedTheme(t *testing.T) {
	f := newFakeThemes("goanime", "dracula", "nord")
	p := themePanelFor(f)
	p.update(keyMsg("down"))
	res := p.update(keyMsg("enter"))
	assert.True(t, res.closed)
	assert.False(t, res.bad)
	assert.Equal(t, []string{"dracula"}, f.saved)
	assert.Equal(t, "dracula", f.active, "the theme stays on")
	assert.Equal(t, "Theme dracula saved", res.message)
}

func TestEnterSaysSoWhenTheSaveFails(t *testing.T) {
	f := newFakeThemes("goanime", "dracula")
	f.saveErr = errors.New("disk full\nsecond line")
	p := themePanelFor(f)
	p.update(keyMsg("down"))
	res := p.update(keyMsg("enter"))
	assert.True(t, res.closed)
	assert.True(t, res.bad)
	assert.Contains(t, res.message, "dracula is on for this session")
	assert.Contains(t, res.message, "disk full second line", "one line, whatever the error looks like")
	assert.Equal(t, "dracula", f.active, "the theme still applies for this run")
}

func TestAThemeThatCannotBeAppliedStaysOnTheOldOne(t *testing.T) {
	f := newFakeThemes("goanime", "dracula")
	f.applyErr = errors.New("theme file vanished")
	p := themePanelFor(f)
	res := p.update(keyMsg("down"))
	assert.False(t, res.changed)
	assert.True(t, p.statusBad)
	assert.Contains(t, p.status, "vanished")
	assert.Contains(t, p.view(80, 24), "vanished")
}

func TestNewCopyWritesAFileAndSelectsIt(t *testing.T) {
	f := newFakeThemes("goanime", "dracula")
	f.createName = "my-dracula"
	p := themePanelFor(f)
	p.update(keyMsg("down"))

	res := p.update(keyMsg("n"))
	assert.True(t, res.changed)
	assert.Equal(t, []string{"dracula"}, f.created)
	assert.Equal(t, 1, f.reloads)
	assert.Equal(t, "my-dracula", p.rows[p.cursor].Name, "the new theme is highlighted")
	assert.Equal(t, "my-dracula", f.active, "and applied")
	assert.False(t, p.statusBad)
	assert.Contains(t, p.status, "Created my-dracula.json in /themes")
	assert.Contains(t, p.status, "press r")
}

func TestNewCopyFailureIsReportedAndChangesNothing(t *testing.T) {
	f := newFakeThemes("goanime", "dracula")
	f.createErr = errors.New("read-only folder")
	p := themePanelFor(f)
	res := p.update(keyMsg("n"))
	assert.False(t, res.changed)
	assert.True(t, p.statusBad)
	assert.Contains(t, p.status, "Could not create the theme: read-only folder")
	assert.Zero(t, f.reloads)
	assert.Len(t, p.rows, 2)
}

func TestReloadPicksUpEditedFiles(t *testing.T) {
	f := newFakeThemes("goanime", "dracula")
	f.pending = []themes.Def{namedDef("fresh", true)}
	p := themePanelFor(f)
	res := p.update(keyMsg("r"))
	assert.Equal(t, 1, f.reloads)
	assert.True(t, res.changed, "the highlighted theme is applied again, so an edited file shows")
	assert.Len(t, p.rows, 3)
	assert.Contains(t, p.status, "reloaded")
	assert.False(t, p.statusBad)

	// A file that cannot be read is named in the status.
	f.problems = []themes.Problem{{Path: "x.json", Err: errors.New("bad")}}
	p.status = ""
	p.update(keyMsg("r"))
	assert.True(t, p.statusBad)
	assert.Contains(t, p.status, "1 theme file(s) have problems")
	assert.Contains(t, p.status, "-list-themes")
}

func TestReloadKeepsTheHighlightOnTheSameTheme(t *testing.T) {
	f := newFakeThemes("goanime", "dracula", "nord")
	p := themePanelFor(f)
	p.update(keyMsg("end"))
	f.defs = f.defs[:3]
	f.defs = append([]themes.Def{namedDef("aaa", true)}, f.defs...)
	p.reload()
	assert.Equal(t, "nord", p.rows[p.cursor].Name)

	f.defs = f.defs[:1] // the list shrinks under the cursor
	p.reload()
	assert.Equal(t, 0, p.cursor)

	f.defs = nil
	p.reload()
	assert.Zero(t, p.cursor)
	_, ok := p.current()
	assert.False(t, ok)
	assert.NotPanics(t, func() {
		p.update(keyMsg("enter"))
		p.update(keyMsg("down"))
		p.update(keyMsg("n"))
		_ = p.view(80, 24)
	}, "an empty list never panics")
}

func TestUnknownKeysDoNothing(t *testing.T) {
	f := newFakeThemes("goanime", "dracula")
	p := themePanelFor(f)
	assert.Equal(t, themeResult{}, p.update(keyMsg("z")))
	assert.Equal(t, themeResult{}, p.update(keyMsg("f3")))
	assert.Empty(t, f.applied)
}

func TestThemePanelFooter(t *testing.T) {
	p := themePanelFor(newFakeThemes("goanime"))
	line := regHintLine(p.hints())
	assert.Equal(t, "enter:keep! | ↑↓:preview | n:new | r:reload | esc:cancel!", line)
	SetPlain(true)
	t.Cleanup(func() { plainMu.Lock(); plainOverride = nil; plainMu.Unlock() })
	assert.Contains(t, regHintLine(p.hints()), "up/dn:preview")
}

func TestThemePanelViewShowsTheListAndTheState(t *testing.T) {
	f := newFakeThemes("goanime", "dracula")
	f.defs = append(f.defs, namedDef("mine", true))
	bad := namedDef("loud", true)
	bad.Warnings = []string{"text on background is 1.0:1, below 4.5:1"}
	f.defs = append(f.defs, bad)
	p := themePanelFor(f)

	view := ansi.Strip(p.view(100, 30))
	for _, want := range []string{"THEMES", "Moving the highlight applies a theme", "goanime", "[saved]", "dracula", "mine", "[yours]", "[yours, low contrast]", "the dracula theme", "1 of 4", "text", "soft", "muted", "selected", "TAG"} {
		assert.Contains(t, view, want)
	}
	assert.Contains(t, view, "▶", "the highlighted row has a pointer")
	lines := strings.Split(view, "\n")
	assert.Empty(t, strings.TrimSpace(lines[len(lines)-2]), "a blank line sets the status apart")
	assert.Equal(t, "1 of 4", strings.TrimSpace(lines[len(lines)-1]))
}

func TestThemePanelViewIsPortuguese(t *testing.T) {
	selectedLanguage.Store(uint32(languagePortuguese))
	t.Cleanup(func() { selectedLanguage.Store(uint32(languageUnset)) })
	p := themePanelFor(newFakeThemes("goanime", "dracula"))
	view := ansi.Strip(p.view(100, 30))
	assert.Contains(t, view, "TEMAS")
	assert.Contains(t, view, "[salvo]")
	assert.Contains(t, view, "1 de 2")
	assert.Equal(t, "enter:manter! | ↑↓:visualizar | n:novo | r:recarregar | esc:cancelar!", regHintLine(p.hints()))
}

func TestThemePanelFitsEverySize(t *testing.T) {
	f := newFakeThemes("goanime", "high-contrast", "dracula", "nord", "gruvbox", "catppuccin", "tokyo-night", "solarized-dark", "solarized-light")
	f.defs = append(f.defs, namedDef("a-custom-theme-with-a-long-name", true))
	for _, size := range [][2]int{{200, 60}, {100, 30}, {80, 24}, {60, 16}, {40, 12}, {30, 8}, {20, 5}, {12, 3}, {5, 1}} {
		w, h := size[0], size[1]
		p := themePanelFor(f)
		for cursor := 0; cursor < len(f.defs); cursor++ {
			p.cursor = cursor
			lines := strings.Split(p.view(w, h), "\n")
			assert.LessOrEqual(t, len(lines), h, "%dx%d cursor %d: height", w, h, cursor)
			for _, line := range lines {
				assert.LessOrEqual(t, ansi.StringWidth(line), w, "%dx%d cursor %d: %q", w, h, cursor, line)
			}
			assert.Contains(t, ansi.Strip(p.view(w, h)), ansi.Truncate(f.defs[cursor].Name, w-3, ""), "%dx%d: the highlighted row is in view", w, h)
		}
	}
}

func TestThemePanelScrollsToKeepTheHighlightInView(t *testing.T) {
	var names []string
	for i := 0; i < 30; i++ {
		names = append(names, "theme-"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	f := newFakeThemes(names...)
	p := themePanelFor(f)
	for range 29 {
		p.update(keyMsg("down"))
		assert.Contains(t, ansi.Strip(p.view(60, 12)), names[p.cursor])
	}
	assert.Positive(t, p.offset)
	for range 29 {
		p.update(keyMsg("up"))
	}
	assert.Contains(t, ansi.Strip(p.view(60, 12)), names[0])
	assert.Zero(t, p.offset)
}

func TestThemePanelDropsTheSampleBeforeTheList(t *testing.T) {
	f := newFakeThemes("goanime", "dracula", "nord", "gruvbox")
	p := themePanelFor(f)
	tall := ansi.Strip(p.view(80, 30))
	short := ansi.Strip(p.view(80, 9))
	assert.Contains(t, tall, "primary")
	assert.NotContains(t, short, "primary", "no room: the sample goes first")
	assert.Contains(t, short, "goanime")
}

func TestThemePanelInPlainMode(t *testing.T) {
	SetPlain(true)
	t.Cleanup(func() { plainMu.Lock(); plainOverride = nil; plainMu.Unlock() })
	p := themePanelFor(newFakeThemes("goanime", "dracula"))
	view := p.view(80, 24)
	assert.Contains(t, view, "Plain mode has no colors")
	assert.NotContains(t, view, "primary", "no color sample without color")
	assert.Contains(t, view, "> goanime", "an ASCII pointer")
	assert.NotContains(t, view, "▶")
}

// ---- createThemeFile --------------------------------------------------------

func TestCreateThemeFileNamesAndWritesACopy(t *testing.T) {
	fsys := themes.NewMemFS()
	c := useThemeFS(t, fsys)

	nord, _ := c.Lookup("nord")
	name, dir, err := createThemeFile(nord, true)
	require.NoError(t, err)
	assert.Equal(t, "my-nord", name)
	assert.Equal(t, filepathDir(themeFile("x")), dir)
	data := string(fsys.Files[themeFile("my-nord")])
	assert.Contains(t, data, `"base": "nord"`)
	assert.Contains(t, data, `"name": "my-nord"`)

	// The file is a theme the catalog accepts once it is loaded.
	c.Reload()
	def, ok := c.Lookup("my-nord")
	require.True(t, ok)
	assert.True(t, def.Custom)

	// Copying the copy takes the next free name, and a copy of a custom theme
	// has no base: it stands alone.
	name, _, err = createThemeFile(def, true)
	require.NoError(t, err)
	assert.Equal(t, "my-my-nord", name)
	assert.NotContains(t, string(fsys.Files[themeFile(name)]), `"base"`)

	// The same built-in again gets a number.
	name, _, err = createThemeFile(nord, true)
	require.NoError(t, err)
	assert.Equal(t, "my-nord-2", name)
	c.Reload()
	name, _, err = createThemeFile(nord, true)
	require.NoError(t, err)
	assert.Equal(t, "my-nord-3", name)
}

func filepathDir(p string) string { return p[:strings.LastIndexAny(p, `/\`)] }

func TestCreateThemeFileSkipsAFileTheCatalogCannotSee(t *testing.T) {
	fsys := themes.NewMemFS()
	fsys.Files[themeFile("my-nord")] = []byte("{") // broken, so not in the catalog
	c := useThemeFS(t, fsys)
	nord, _ := c.Lookup("nord")
	name, _, err := createThemeFile(nord, true)
	require.NoError(t, err)
	assert.Equal(t, "my-nord-2", name)
	assert.Equal(t, "{", string(fsys.Files[themeFile("my-nord")]), "the broken file is left as it was")
}

func TestCreateThemeFileFailures(t *testing.T) {
	fsys := themes.NewMemFS()
	c := useThemeFS(t, fsys)
	nord, _ := c.Lookup("nord")

	boom := errors.New("read-only")
	fsys.WriteErr[themeFile("my-nord")] = boom
	_, _, err := createThemeFile(nord, true)
	assert.ErrorIs(t, err, boom)

	// Every name taken: give up instead of looping.
	fsys2 := themes.NewMemFS()
	c2 := useThemeFS(t, fsys2)
	nord, _ = c2.Lookup("nord")
	for i := 1; i <= 99; i++ {
		n := "my-nord"
		if i > 1 {
			n = "my-nord-" + itoa(i)
		}
		fsys2.Files[themeFile(n)] = []byte("{")
	}
	_, _, err = createThemeFile(nord, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "free name")
}

func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return itoa(i/10) + string(rune('0'+i%10))
}

func TestCreateThemeFileKeepsTheNameShort(t *testing.T) {
	fsys := themes.NewMemFS()
	c := useThemeFS(t, fsys)
	long := themes.Def{Name: strings.Repeat("a", 30), Custom: true, Dark: themes.Builtin()[2].Dark}
	_ = c
	name, _, err := createThemeFile(long, true)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(name), themes.MaxNameLength)
	assert.NoError(t, themes.ValidateName(name))
}

func TestRealThemeHostIsWiredToTheProcess(t *testing.T) {
	fsys := themes.NewMemFS()
	c := useThemeFS(t, fsys)
	h := realThemeHost()
	assert.Equal(t, len(c.All()), len(h.List()))
	require.NoError(t, h.Apply("nord"))
	assert.Equal(t, "nord", h.Active())
	require.NoError(t, h.Save("nord"))
	saved, err := c.Store().LoadPreference()
	require.NoError(t, err)
	assert.Equal(t, "nord", saved)
	fsys.Files[themeFile("later")] = customThemeJSON("later", "#112233")
	h.Reload()
	assert.Len(t, h.List(), len(themes.Builtin())+1)
	assert.Empty(t, h.Problems())
	nord, _ := c.Lookup("nord")
	name, _, err := h.Create(nord, true)
	require.NoError(t, err)
	assert.Equal(t, "my-nord", name)
	assert.Error(t, h.Apply("nope"))
}

// ---- metatest: the panel's contract -----------------------------------------

// panelViolations drives a panel built by newPanel through one scripted
// session and reports every promise it broke.
func panelViolations(newPanel func(*Theme, themeHost) panelDriver) []string {
	f := newFakeThemes("goanime", "dracula", "nord")
	th := NewTheme(true)
	p := newPanel(&th, f.host())
	var out []string

	if r := p.Update(keyMsg("down")); !r.changed || f.active != "dracula" {
		out = append(out, "moving does not apply the theme")
	}
	if r := p.Update(keyMsg("esc")); !r.closed || f.active != "goanime" {
		out = append(out, "esc does not restore the previous theme")
	}
	if len(f.saved) != 0 {
		out = append(out, "esc saved something")
	}

	f = newFakeThemes("goanime", "dracula", "nord")
	p = newPanel(&th, f.host())
	p.Update(keyMsg("down"))
	p.Update(keyMsg("down"))
	r := p.Update(keyMsg("enter"))
	if !r.closed || len(f.saved) != 1 || f.saved[0] != "nord" || f.active != "nord" {
		out = append(out, "enter does not keep and save the highlighted theme")
	}

	f = newFakeThemes("goanime", "dracula")
	f.saveErr = errors.New("x")
	p = newPanel(&th, f.host())
	if r := p.Update(keyMsg("enter")); !r.bad || r.message == "" {
		out = append(out, "a failed save is not reported")
	}

	f = newFakeThemes("goanime", "dracula")
	p = newPanel(&th, f.host())
	p.Update(keyMsg("up"))
	p.Update(keyMsg("k"))
	if len(f.applied) != 0 {
		out = append(out, "moving past the start applied something")
	}
	if !strings.Contains(ansi.Strip(p.View(80, 24)), "dracula") {
		out = append(out, "the view does not list the themes")
	}
	for _, line := range strings.Split(p.View(20, 6), "\n") {
		if ansi.StringWidth(line) > 20 {
			out = append(out, "a line is wider than the terminal")
			break
		}
	}
	return out
}

// panelDriver is what the contract needs from a panel.
type panelDriver interface {
	Update(tea.KeyPressMsg) themeResult
	View(w, h int) string
}

type realPanel struct{ p *themePanel }

func (r realPanel) Update(m tea.KeyPressMsg) themeResult { return r.p.update(m) }
func (r realPanel) View(w, h int) string                 { return r.p.view(w, h) }

// mutantPanel wraps the real panel and changes one behavior.
type mutantPanel struct {
	realPanel
	update func(inner realPanel, m tea.KeyPressMsg) themeResult
	view   func(inner realPanel, w, h int) string
}

func (m mutantPanel) Update(k tea.KeyPressMsg) themeResult {
	if m.update != nil {
		return m.update(m.realPanel, k)
	}
	return m.realPanel.Update(k)
}

func (m mutantPanel) View(w, h int) string {
	if m.view != nil {
		return m.view(m.realPanel, w, h)
	}
	return m.realPanel.View(w, h)
}

func TestThemePanelMeta(t *testing.T) {
	genuine := func(th *Theme, h themeHost) panelDriver { return realPanel{newThemePanel(th, h)} }
	assert.Empty(t, panelViolations(genuine), "the real panel keeps its promises")

	mutate := func(up func(realPanel, tea.KeyPressMsg) themeResult, view func(realPanel, int, int) string) func(*Theme, themeHost) panelDriver {
		return func(th *Theme, h themeHost) panelDriver {
			return mutantPanel{realPanel: realPanel{newThemePanel(th, h)}, update: up, view: view}
		}
	}
	mutants := map[string]func(*Theme, themeHost) panelDriver{
		"esc keeps the previewed theme": mutate(func(in realPanel, k tea.KeyPressMsg) themeResult {
			if k.String() == "esc" {
				return themeResult{closed: true}
			}
			return in.Update(k)
		}, nil),
		"esc saves": mutate(func(in realPanel, k tea.KeyPressMsg) themeResult {
			if k.String() == "esc" {
				_ = in.p.host.Save("goanime")
			}
			return in.Update(k)
		}, nil),
		"enter does not save": mutate(func(in realPanel, k tea.KeyPressMsg) themeResult {
			if k.String() == "enter" {
				return themeResult{closed: true, message: "ok"}
			}
			return in.Update(k)
		}, nil),
		"enter saves the original": mutate(func(in realPanel, k tea.KeyPressMsg) themeResult {
			if k.String() == "enter" {
				_ = in.p.host.Save(in.p.original)
				return themeResult{closed: true, message: "ok"}
			}
			return in.Update(k)
		}, nil),
		"moving does not apply": mutate(func(in realPanel, k tea.KeyPressMsg) themeResult {
			if k.String() == "down" {
				in.p.cursor++
				return themeResult{}
			}
			return in.Update(k)
		}, nil),
		"save error swallowed": mutate(func(in realPanel, k tea.KeyPressMsg) themeResult {
			r := in.Update(k)
			r.bad = false
			r.message = ""
			if k.String() == "enter" {
				r.message = "saved"
			}
			return r
		}, nil),
		"up applies at the start": mutate(func(in realPanel, k tea.KeyPressMsg) themeResult {
			if k.String() == "up" || k.String() == "k" {
				_ = in.p.host.Apply(in.p.rows[0].Name)
			}
			return in.Update(k)
		}, nil),
		"view lists nothing": mutate(nil, func(in realPanel, w, h int) string { return "THEMES" }),
		"view ignores the width": mutate(nil, func(in realPanel, w, h int) string {
			return in.View(w+40, h)
		}),
	}
	for name, mk := range mutants {
		assert.NotEmpty(t, panelViolations(mk), "mutant not caught: "+name)
	}
}
