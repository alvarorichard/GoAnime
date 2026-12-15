package themes

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hexCases is shared by the unit test and the metatest of ParseHex.
var hexCases = []struct {
	in      string
	r, g, b uint8
	ok      bool
}{
	{"#000000", 0, 0, 0, true},
	{"#FFFFFF", 255, 255, 255, true},
	{"#a3001f", 0xA3, 0x00, 0x1F, true},
	{"A3001F", 0xA3, 0x00, 0x1F, true},
	{"  #A3001F  ", 0xA3, 0x00, 0x1F, true},
	{"#abc", 0xAA, 0xBB, 0xCC, true},
	{"#0f0", 0x00, 0xFF, 0x00, true},
	{"", 0, 0, 0, false},
	{"#", 0, 0, 0, false},
	{"#12", 0, 0, 0, false},
	{"#12345", 0, 0, 0, false},
	{"#1234567", 0, 0, 0, false},
	{"#GGGGGG", 0, 0, 0, false},
	{"red", 0, 0, 0, false},
	{"#12 456", 0, 0, 0, false},
}

func TestParseHex(t *testing.T) {
	t.Parallel()
	for _, tc := range hexCases {
		r, g, b, err := ParseHex(tc.in)
		if !tc.ok {
			assert.Error(t, err, tc.in)
			continue
		}
		require.NoError(t, err, tc.in)
		assert.Equal(t, [3]uint8{tc.r, tc.g, tc.b}, [3]uint8{r, g, b}, tc.in)
	}
}

func TestNormalizeHex(t *testing.T) {
	t.Parallel()
	got, err := NormalizeHex("#abc")
	require.NoError(t, err)
	assert.Equal(t, "#AABBCC", got)
	got, err = NormalizeHex("a3001f")
	require.NoError(t, err)
	assert.Equal(t, "#A3001F", got)
	_, err = NormalizeHex("nope")
	assert.Error(t, err)
}

func TestMix(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "#000000", Mix("#000000", "#FFFFFF", 0))
	assert.Equal(t, "#FFFFFF", Mix("#000000", "#FFFFFF", 1))
	assert.Equal(t, "#808080", Mix("#000000", "#FFFFFF", 0.5))
	assert.Equal(t, "#BFBFBF", Mix("#FFFFFF", "#000000", 0.25), "mixing toward a darker color")
	assert.Equal(t, "#FF8000", Mix("#FF0000", "#FFFF00", 0.5), "channels mix independently")
	assert.Equal(t, "#FFFFFF", Mix("#000000", "#FFFFFF", 9), "t above 1 is clamped")
	assert.Equal(t, "#000000", Mix("#000000", "#FFFFFF", -3), "t below 0 is clamped")
	assert.Equal(t, "#0A0A0A", Mix("#000000", "#323232", 0.2))
	assert.Equal(t, "nope", Mix("nope", "#FFFFFF", 0.5), "an unreadable color comes back unchanged")
	assert.Equal(t, "#123456", Mix("#123456", "nope", 0.5))
}

func TestContrast(t *testing.T) {
	t.Parallel()
	ratio, err := Contrast("#000000", "#FFFFFF")
	require.NoError(t, err)
	assert.InDelta(t, 21, ratio, 0.01)
	rev, err := Contrast("#FFFFFF", "#000000")
	require.NoError(t, err)
	assert.InDelta(t, ratio, rev, 1e-9, "order does not matter")
	same, err := Contrast("#777777", "#777777")
	require.NoError(t, err)
	assert.InDelta(t, 1, same, 1e-9)
	_, err = Contrast("x", "#FFFFFF")
	assert.Error(t, err)
	_, err = Contrast("#FFFFFF", "x")
	assert.Error(t, err)
	// The documented figure of the default theme: text on its ink ground.
	d, err := Contrast("#E6EBF0", "#0B0B0E")
	require.NoError(t, err)
	assert.Greater(t, d, 15.0)
}

func TestLuminanceEndpoints(t *testing.T) {
	t.Parallel()
	black, err := Luminance("#000")
	require.NoError(t, err)
	white, err := Luminance("#FFF")
	require.NoError(t, err)
	assert.Zero(t, black)
	assert.InDelta(t, 1, white, 1e-9)
	_, err = Luminance("")
	assert.Error(t, err)
	// Below the linear threshold the sRGB curve is a straight line.
	dim, err := Luminance("#030303")
	require.NoError(t, err)
	assert.InDelta(t, 3.0/255/12.92, dim, 1e-9)
	assert.False(t, math.IsNaN(dim))
}

func TestFieldsAreConsistent(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	var p Palette
	for _, f := range Fields {
		assert.False(t, seen[f.Key], "duplicate key "+f.Key)
		seen[f.Key] = true
		assert.NotEmpty(t, f.Doc, f.Key)
		assert.True(t, p.Set(f.Key, "#123456"), f.Key)
		got, ok := p.Get(f.Key)
		assert.True(t, ok, f.Key)
		assert.Equal(t, "#123456", got, f.Key)
		byKey, ok := FieldByKey(f.Key)
		assert.True(t, ok)
		assert.Equal(t, f.Key, byKey.Key)
	}
	assert.Len(t, FieldKeys(), len(Fields))
	assert.False(t, p.Set("nope", "#000000"))
	_, ok := p.Get("nope")
	assert.False(t, ok)
	_, ok = FieldByKey("nope")
	assert.False(t, ok)

	// Every field is a distinct slot: setting them all to different values
	// leaves them all different.
	var q Palette
	for i, f := range Fields {
		q.Set(f.Key, string(rune('a'+i)))
	}
	values := map[string]bool{}
	for _, f := range Fields {
		v, _ := q.Get(f.Key)
		assert.False(t, values[v], "two fields share a slot: "+f.Key)
		values[v] = true
	}
}

func TestResolvedFillsDerivedColors(t *testing.T) {
	t.Parallel()
	p := Palette{
		Background: "#000", Text: "#fff", Soft: "#eee", Muted: "#ccc", Faint: "#444", Border: "#333", Raised: "#222",
		Primary: "#f00", Accent: "#00f", OnAccent: "#fff", Panel: "#111", PanelText: "#fff", PanelMuted: "#aaa", PanelLabel: "#f00",
	}
	r := p.Resolved()
	assert.Equal(t, "#000000", r.Background, "short colors are normalized")
	assert.Equal(t, Mix("#0000FF", "#FFFFFF", 0.85), r.SelectedMuted)
	assert.Equal(t, Mix("#0000FF", "#FFFFFF", 0.5), r.SelectedFaint)
	assert.Equal(t, Mix("#111111", "#FFFFFF", 0.5), r.PanelTone)
	assert.Equal(t, Mix("#111111", "#FFFFFF", 0.18), r.PanelTrack)
	assert.Equal(t, "#FFFFFF", r.PanelCode)
	assert.Equal(t, "#111111", r.PanelCodeText)
	assert.Empty(t, r.Problems())
	assert.Empty(t, p.SelectedMuted, "Resolved does not change the receiver")

	// A color set by hand is kept, not derived over.
	p.SelectedMuted = "#123456"
	p.PanelCode = "#abcdef"
	r = p.Resolved()
	assert.Equal(t, "#123456", r.SelectedMuted)
	assert.Equal(t, "#ABCDEF", r.PanelCode)
}

func TestProblems(t *testing.T) {
	t.Parallel()
	empty := Palette{}
	assert.Len(t, empty.Problems(), 14, "every required color is missing")
	p := Builtin()[0].Dark.Resolved()
	assert.Empty(t, p.Problems())
	p.Text = "banana"
	p.Soft = ""
	p.PanelTone = "wrong" // optional, but set, so it must be readable
	got := p.Problems()
	require.Len(t, got, 3)
	assert.Contains(t, got[0], "text")
	assert.Contains(t, got[1], "soft is missing")
	assert.Contains(t, got[2], "panel_tone")
	p.PanelTone = ""
	assert.Len(t, p.Problems(), 2, "an optional color may stay empty")
}

func TestWarnings(t *testing.T) {
	t.Parallel()
	good := Builtin()[0].Dark.Resolved()
	assert.Empty(t, good.Warnings())

	bad := good
	bad.Text = "#101012" // almost the ground
	w := bad.Warnings()
	require.Len(t, w, 1)
	assert.Contains(t, w[0], "text on background")
	assert.Contains(t, w[0], "below 4.5:1")

	bad = good
	bad.OnAccent = bad.Accent
	assert.Contains(t, bad.Warnings()[0], "on_accent on accent is 1.0:1")

	// A palette that cannot be read has nothing to say about contrast.
	unreadable := Palette{Text: "x"}
	assert.Empty(t, unreadable.Warnings())
}

// ---- metatest: ParseHex ----------------------------------------------------

type hexFn func(string) (uint8, uint8, uint8, error)

// hexViolations runs the shared case table against any ParseHex.
func hexViolations(fn hexFn) []string {
	var out []string
	for _, tc := range hexCases {
		r, g, b, err := fn(tc.in)
		switch {
		case tc.ok && err != nil:
			out = append(out, "rejects "+tc.in)
		case !tc.ok && err == nil:
			out = append(out, "accepts "+tc.in)
		case tc.ok && [3]uint8{r, g, b} != [3]uint8{tc.r, tc.g, tc.b}:
			out = append(out, "misreads "+tc.in)
		}
	}
	return out
}

func TestParseHexMeta(t *testing.T) {
	t.Parallel()
	assert.Empty(t, hexViolations(ParseHex), "the real ParseHex satisfies its contract")

	mutants := map[string]hexFn{
		"no short form": func(s string) (uint8, uint8, uint8, error) {
			if len(s) == 4 {
				return 0, 0, 0, assert.AnError
			}
			return ParseHex(s)
		},
		"accepts any length": func(s string) (uint8, uint8, uint8, error) {
			r, g, b, err := ParseHex(s)
			if err != nil {
				return 0, 0, 0, nil //nolint:nilerr // the mutant under test swallows the error on purpose
			}
			return r, g, b, nil
		},
		"swaps red and blue": func(s string) (uint8, uint8, uint8, error) {
			r, g, b, err := ParseHex(s)
			return b, g, r, err
		},
		"no trim": func(s string) (uint8, uint8, uint8, error) {
			if s != "" && s[0] == ' ' {
				return 0, 0, 0, assert.AnError
			}
			return ParseHex(s)
		},
		"short form not doubled": func(s string) (uint8, uint8, uint8, error) {
			r, g, b, err := ParseHex(s)
			if err == nil && len(s) == 4 {
				return r & 0x0F, g & 0x0F, b & 0x0F, nil
			}
			return r, g, b, err
		},
	}
	for name, fn := range mutants {
		assert.NotEmpty(t, hexViolations(fn), "mutant not caught: "+name)
	}
}
