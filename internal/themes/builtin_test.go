package themes

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// defViolations is the contract every theme must satisfy, built-in or not:
// a name, at least one palette, every palette complete and readable.
func defViolations(d Def) []string {
	var out []string
	if err := ValidateName(d.Name); err != nil && !reserved[d.Name] {
		out = append(out, "bad name: "+err.Error())
	}
	if d.Dark == nil && d.Light == nil {
		out = append(out, "no palette")
	}
	for label, p := range map[string]*Palette{"dark": d.Dark, "light": d.Light} {
		if p == nil {
			continue
		}
		if probs := p.Problems(); len(probs) > 0 {
			out = append(out, label+": "+probs[0])
			continue
		}
		if warns := p.Warnings(); len(warns) > 0 {
			out = append(out, label+": "+warns[0])
		}
		r := p.Resolved()
		for _, f := range Fields {
			if v, _ := r.Get(f.Key); v == "" {
				out = append(out, label+": "+f.Key+" is empty after Resolved")
			}
		}
	}
	return out
}

func TestBuiltinThemesSatisfyTheContract(t *testing.T) {
	t.Parallel()
	all := Builtin()
	require.GreaterOrEqual(t, len(all), 9)
	assert.Equal(t, DefaultName, all[0].Name, "the default comes first")
	seen := map[string]bool{}
	for _, d := range all {
		assert.False(t, seen[d.Name], "duplicate "+d.Name)
		seen[d.Name] = true
		assert.Empty(t, defViolations(d), d.Name)
		assert.NotEmpty(t, d.Description, d.Name)
		assert.False(t, d.Custom, d.Name)
		assert.Empty(t, d.Path, d.Name)
		assert.True(t, IsBuiltin(d.Name), d.Name)
	}
	assert.False(t, IsBuiltin("nope"))
	assert.Equal(t, len(all), len(BuiltinNames()))
}

// The default theme is the palette the interface had before themes existed.
func TestDefaultThemeKeepsTheOriginalColors(t *testing.T) {
	t.Parallel()
	d := Builtin()[0]
	dark, isDark := d.Palette(true)
	assert.True(t, isDark)
	assert.Equal(t, "#FF5C70", dark.Primary)
	assert.Equal(t, "#A3001F", dark.Accent)
	assert.Equal(t, "#F5F7FA", dark.Panel)
	assert.Equal(t, "#FFD9DF", dark.SelectedMuted)
	light, isDark := d.Palette(false)
	assert.False(t, isDark)
	assert.Equal(t, "#A3001F", light.Primary)
	assert.Equal(t, "#111116", light.Panel)
	assert.Equal(t, "#24242C", light.PanelCode)
}

func TestDefPalettePicksTheVariant(t *testing.T) {
	t.Parallel()
	dark := Palette{Background: "#000000"}
	light := Palette{Background: "#FFFFFF"}

	both := Def{Dark: &dark, Light: &light}
	assert.True(t, both.Adaptive())
	p, isDark := both.Palette(true)
	assert.True(t, isDark)
	assert.Equal(t, "#000000", p.Background)
	p, isDark = both.Palette(false)
	assert.False(t, isDark)
	assert.Equal(t, "#FFFFFF", p.Background)

	onlyDark := Def{Dark: &dark}
	assert.False(t, onlyDark.Adaptive())
	p, isDark = onlyDark.Palette(false)
	assert.True(t, isDark, "a dark-only theme stays dark on a light terminal")
	assert.Equal(t, "#000000", p.Background)

	onlyLight := Def{Light: &light}
	p, isDark = onlyLight.Palette(true)
	assert.False(t, isDark, "a light-only theme stays light on a dark terminal")
	assert.Equal(t, "#FFFFFF", p.Background)

	// A theme with nothing falls back to the default instead of drawing blank.
	p, isDark = Def{}.Palette(true)
	assert.True(t, isDark)
	assert.Equal(t, "#FF5C70", p.Primary)
}

// ---- metatest: the contract helper must see what is wrong -------------------

func TestDefContractMeta(t *testing.T) {
	t.Parallel()
	good := Builtin()[2]
	require.Empty(t, defViolations(good))

	clone := func(mut func(d *Def, p *Palette)) Def {
		d := good
		p := *good.Dark
		d.Dark = &p
		mut(&d, &p)
		return d
	}
	mutants := map[string]Def{
		"no palette":        {Name: "empty"},
		"bad name":          clone(func(d *Def, _ *Palette) { d.Name = "Bad Name" }),
		"missing color":     clone(func(_ *Def, p *Palette) { p.Text = "" }),
		"unreadable color":  clone(func(_ *Def, p *Palette) { p.Accent = "red" }),
		"text unreadable":   clone(func(_ *Def, p *Palette) { p.Text = p.Background }),
		"accent text swap":  clone(func(_ *Def, p *Palette) { p.OnAccent = p.Accent }),
		"panel text faded":  clone(func(_ *Def, p *Palette) { p.PanelText = p.Panel }),
		"muted invisible":   clone(func(_ *Def, p *Palette) { p.Muted = p.Background }),
		"primary invisible": clone(func(_ *Def, p *Palette) { p.Primary = p.Background }),
	}
	for name, d := range mutants {
		assert.NotEmpty(t, defViolations(d), "mutant not caught: "+name)
	}
}
