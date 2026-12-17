package themes

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fileCase is one theme file and what ParseFile must make of it.
type fileCase struct {
	name    string
	stem    string
	json    string
	wantErr string // empty: the file is valid
	check   func(t require.TestingT, d Def)
}

const fullColors = `"colors": {
	"background":"#101014","text":"#EEEEF2","soft":"#D0D0D8","muted":"#A0A0B0","faint":"#505060",
	"border":"#303040","raised":"#202030","primary":"#FF8800","accent":"#FF8800","on_accent":"#101014",
	"panel":"#202030","panel_text":"#EEEEF2","panel_muted":"#A0A0B0","panel_label":"#FF8800"}`

var fileCases = []fileCase{
	{name: "complete theme", stem: "x", json: `{"name":"Sunset","description":" warm ","variant":"dark",` + fullColors + `}`,
		check: func(t require.TestingT, d Def) {
			assert.Equal(t, "sunset", d.Name, "names are lower-cased")
			assert.Equal(t, "warm", d.Description, "descriptions are trimmed")
			assert.True(t, d.Custom)
			require.NotNil(t, d.Dark)
			assert.Nil(t, d.Light)
			assert.Equal(t, "#FF8800", d.Dark.Primary)
		}},
	{name: "name comes from the file name", stem: "Dusk", json: `{` + fullColors + `}`,
		check: func(t require.TestingT, d Def) { assert.Equal(t, "dusk", d.Name) }},
	{name: "light variant", stem: "paper", json: `{"variant":"light",` + fullColors + `}`,
		check: func(t require.TestingT, d Def) {
			assert.Nil(t, d.Dark)
			require.NotNil(t, d.Light)
		}},
	{name: "short colors are normalized", stem: "x", json: `{"base":"nord","colors":{"accent":"#f80"}}`,
		check: func(t require.TestingT, d Def) { assert.Equal(t, "#FF8800", d.Dark.Accent) }},
	{name: "base fills the colors the file leaves out", stem: "mine", json: `{"base":"dracula","colors":{"primary":"#00FF88"}}`,
		check: func(t require.TestingT, d Def) {
			assert.Equal(t, "#00FF88", d.Dark.Primary)
			assert.Equal(t, "#282A36", d.Dark.Background, "inherited")
		}},
	{name: "adaptive base defaults to dark", stem: "mine", json: `{"base":"goanime"}`,
		check: func(t require.TestingT, d Def) {
			require.NotNil(t, d.Dark)
			assert.Equal(t, "#FF5C70", d.Dark.Primary)
		}},
	{name: "adaptive base can be taken light", stem: "mine", json: `{"base":"goanime","variant":"light"}`,
		check: func(t require.TestingT, d Def) {
			require.NotNil(t, d.Light)
			assert.Equal(t, "#A3001F", d.Light.Primary)
		}},
	{name: "single-variant light base", stem: "mine", json: `{"base":"solarized-light"}`,
		check: func(t require.TestingT, d Def) { require.NotNil(t, d.Light) }},
	{name: "low contrast loads with a warning", stem: "x", json: `{"base":"nord","colors":{"text":"#2E3441"}}`,
		check: func(t require.TestingT, d Def) {
			require.NotEmpty(t, d.Warnings)
			assert.Contains(t, d.Warnings[0], "text on background")
		}},

	{name: "not JSON", stem: "x", json: `nope`, wantErr: "not valid JSON"},
	{name: "newer version", stem: "x", json: `{"version":99,` + fullColors + `}`, wantErr: "version 99"},
	{name: "unknown color", stem: "x", json: `{"base":"nord","colors":{"acent":"#FFFFFF"}}`, wantErr: `unknown color "acent"`},
	{name: "unreadable color", stem: "x", json: `{"base":"nord","colors":{"accent":"orange"}}`, wantErr: "color accent"},
	{name: "missing colors without a base", stem: "x", json: `{"colors":{"text":"#FFFFFF"}}`, wantErr: "background is missing"},
	{name: "no colors at all", stem: "x", json: `{}`, wantErr: "background is missing"},
	{name: "unknown base", stem: "x", json: `{"base":"nordic"}`, wantErr: `base "nordic" is not a built-in theme`},
	{name: "custom theme as base", stem: "x", json: `{"base":"mine"}`, wantErr: "is not a built-in theme"},
	{name: "bad variant", stem: "x", json: `{"variant":"dim","base":"nord"}`, wantErr: `variant "dim"`},
	{name: "base has only dark", stem: "x", json: `{"base":"nord","variant":"light"}`, wantErr: `base "nord" only has a dark palette, not light`},
	{name: "base has only light", stem: "x", json: `{"base":"solarized-light","variant":"dark"}`, wantErr: `only has a light palette, not dark`},
	{name: "built-in name", stem: "x", json: `{"name":"nord","base":"nord"}`, wantErr: "taken by a built-in theme"},
	{name: "reserved name", stem: "x", json: `{"name":"dark","base":"nord"}`, wantErr: "reserved"},
	{name: "bad name", stem: "x", json: `{"name":"has space","base":"nord"}`, wantErr: "lower-case letters"},
	{name: "no name at all", stem: "", json: `{"base":"nord"}`, wantErr: "needs a name"},
}

func TestParseFile(t *testing.T) {
	t.Parallel()
	for _, tc := range fileCases {
		def, err := ParseFile([]byte(tc.json), tc.stem)
		if tc.wantErr != "" {
			require.Error(t, err, tc.name)
			assert.Contains(t, err.Error(), tc.wantErr, tc.name)
			continue
		}
		require.NoError(t, err, tc.name)
		assert.Empty(t, defViolations(withoutWarnings(def)), tc.name)
		if tc.check != nil {
			tc.check(t, def)
		}
	}
}

func withoutWarnings(d Def) Def {
	d.Warnings = nil
	if d.Dark != nil && len(d.Dark.Warnings()) > 0 {
		good := Builtin()[2].Dark.Resolved()
		return Def{Name: d.Name, Dark: &good}
	}
	return d
}

func TestParseFileReportsEveryProblemAtOnce(t *testing.T) {
	t.Parallel()
	_, err := ParseFile([]byte(`{"name":"Bad Name","variant":"dim","base":"nordic","colors":{"zzz":"#000000","text":"nope"}}`), "x")
	require.Error(t, err)
	msg := err.Error()
	for _, want := range []string{"lower-case letters", `variant "dim"`, `base "nordic"`, `unknown color "zzz"`, "color text"} {
		assert.Contains(t, msg, want)
	}
}

func TestValidateName(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"a", "x1", "n9", "z", "my-theme", "my_theme", "0day", "9lives", strings.Repeat("a", MaxNameLength)} {
		assert.NoError(t, ValidateName(ok), ok)
	}
	for _, bad := range []string{"", "-lead", "_lead", "Upper", "has space", "dot.dot", "ação", "dark", "light", "auto", "default", "none", strings.Repeat("a", MaxNameLength+1)} {
		assert.Error(t, ValidateName(bad), bad)
	}
	assert.Equal(t, "nord", CanonicalName("  NoRd "))
}

func TestNewFileRoundTrips(t *testing.T) {
	t.Parallel()
	for _, base := range Builtin() {
		for _, dark := range []bool{true, false} {
			pal, isDark := base.Palette(dark)
			data := NewFile("copy-of-"+base.Name, "a \"quoted\" note", base.Name, isDark, &pal)
			def, err := ParseFile(data, "ignored")
			require.NoError(t, err, base.Name+"\n"+string(data))
			assert.Equal(t, "copy-of-"+base.Name, def.Name)
			assert.Equal(t, `a "quoted" note`, def.Description)
			got, gotDark := def.Palette(true)
			assert.Equal(t, isDark, gotDark)
			assert.Equal(t, pal, got, "every color survives the round trip")
		}
	}
	// Without a base the file still stands alone.
	pal, _ := Builtin()[3].Palette(true)
	def, err := ParseFile(NewFile("solo", "", "", true, &pal), "x")
	require.NoError(t, err)
	assert.Equal(t, "solo", def.Name)
	assert.NotContains(t, string(NewFile("solo", "", "", true, &pal)), `"base"`)
}

// ---- metatest: ParseFile ----------------------------------------------------

type parseFn func(data []byte, stem string) (Def, error)

// parseViolations runs the shared case table against any ParseFile.
func parseViolations(fn parseFn) []string {
	var out []string
	for _, tc := range fileCases {
		def, err := fn([]byte(tc.json), tc.stem)
		switch {
		case tc.wantErr != "" && err == nil:
			out = append(out, "accepts: "+tc.name)
		case tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr):
			out = append(out, "wrong reason: "+tc.name)
		case tc.wantErr == "" && err != nil:
			out = append(out, "rejects: "+tc.name)
		case tc.wantErr == "" && tc.check != nil:
			if checkFails(tc.check, def) {
				out = append(out, "misreads: "+tc.name)
			}
		}
	}
	return out
}

// probeT records whether a check failed, without failing the real test.
type probeT struct{ failed bool }

func (p *probeT) Errorf(string, ...any) { p.failed = true }
func (p *probeT) FailNow()              { p.failed = true; panic("check failed") }

// checkFails runs a case's check on a theme and reports whether it failed. A
// check that panics on a theme the mutant broke has failed too.
func checkFails(check func(t require.TestingT, d Def), d Def) (failed bool) {
	probe := &probeT{}
	defer func() {
		if recover() != nil {
			failed = true
		}
	}()
	check(probe, d)
	return probe.failed
}

func TestParseFileMeta(t *testing.T) {
	t.Parallel()
	assert.Empty(t, parseViolations(ParseFile), "the real ParseFile satisfies its contract")

	mutants := map[string]parseFn{
		"ignores unknown colors": func(d []byte, s string) (Def, error) {
			return ParseFile([]byte(strings.ReplaceAll(string(d), `"acent"`, `"accent"`)), s)
		},
		"never reports": func(d []byte, s string) (Def, error) {
			def, _ := ParseFile(d, s)
			return def, nil
		},
		"always rejects": func([]byte, string) (Def, error) { return Def{}, assert.AnError },
		"keeps the name's case": func(d []byte, s string) (Def, error) {
			def, err := ParseFile(d, s)
			if err == nil && def.Name == "sunset" {
				def.Name = "Sunset"
			}
			return def, err
		},
		"drops the description trim": func(d []byte, s string) (Def, error) {
			def, err := ParseFile(d, s)
			if err == nil && def.Description == "warm" {
				def.Description = " warm "
			}
			return def, err
		},
		"light taken as dark": func(d []byte, s string) (Def, error) {
			def, err := ParseFile(d, s)
			if err == nil && def.Light != nil {
				def.Dark, def.Light = def.Light, nil
			}
			return def, err
		},
		"base colors lost": func(d []byte, s string) (Def, error) {
			def, err := ParseFile(d, s)
			if err == nil && def.Dark != nil && def.Dark.Background == "#282A36" {
				def.Dark.Background = ""
			}
			return def, err
		},
		"warnings dropped": func(d []byte, s string) (Def, error) {
			def, err := ParseFile(d, s)
			def.Warnings = nil
			return def, err
		},
		"not marked custom": func(d []byte, s string) (Def, error) {
			def, err := ParseFile(d, s)
			def.Custom = false
			return def, err
		},
	}
	for name, fn := range mutants {
		assert.NotEmpty(t, parseViolations(fn), "mutant not caught: "+name)
	}
}

func TestDecorComesFromTheBaseAndSurvivesTheRoundTrip(t *testing.T) {
	t.Parallel()
	def, err := ParseFile([]byte(`{"base":"evangelion"}`), "mine")
	require.NoError(t, err)
	assert.Equal(t, DecorNERV, def.Decor)
	def, err = ParseFile([]byte(`{"base":"nord"}`), "mine")
	require.NoError(t, err)
	assert.Empty(t, def.Decor)

	hazard := 0
	for _, d := range Builtin() {
		if d.Decor == DecorNERV {
			hazard++
			assert.Contains(t, d.Name, "evangelion")
		}
	}
	assert.Equal(t, 3, hazard)
}

func TestAlertFollowsPrimaryUnlessSet(t *testing.T) {
	t.Parallel()
	def, err := ParseFile([]byte(`{"base":"nord"}`), "mine")
	require.NoError(t, err)
	assert.Equal(t, def.Dark.Resolved().Primary, def.Dark.Resolved().Alert)
	def, err = ParseFile([]byte(`{"base":"evangelion","colors":{"alert":"#00FF00"}}`), "mine")
	require.NoError(t, err)
	assert.Equal(t, "#00FF00", def.Dark.Resolved().Alert)
}
