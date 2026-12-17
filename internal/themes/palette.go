// Package themes holds GoAnime's color themes: the palette every screen is
// drawn from, the built-in themes, the format of a theme file the user writes,
// and where the choice is saved. It knows nothing about lipgloss or bubbletea,
// so the TUI turns a Palette into styles and every rule here is testable with
// plain strings and an in-memory file system.
package themes

import (
	"encoding/hex"
	"fmt"
	"math"
	"strings"
)

// Palette is every color a screen is drawn from, as "#RRGGBB" text.
//
// The first block is what a theme file sets. The second block is derived from
// the first when left empty, so a theme can be as short as thirteen colors and
// still style every part of the interface.
type Palette struct {
	Background string // the terminal ground; the text color of a tag
	Text       string // body text
	Soft       string // secondary text that still reads as content
	Muted      string // descriptions, counts and help text
	Faint      string // separators; never carries meaning alone
	Border     string // horizontal rules
	Raised     string // the fill behind a key in the footer
	Primary    string // the accent for text: current step, marks, prompts
	Accent     string // the fill of the header, the cursor row and notices
	OnAccent   string // text drawn on the accent fill
	Panel      string // the fill behind a details panel
	PanelText  string // text inside a panel
	PanelMuted string // labels inside a panel
	PanelLabel string // a panel's heading

	// Derived when empty.
	SelectedMuted string // secondary text on the cursor row
	SelectedFaint string // the empty part of a bar on the cursor row
	PanelTone     string // the halftone dots in a panel's corner
	PanelTrack    string // the rest of a bar inside a panel
	PanelCode     string // the fill behind a command line in a panel
	PanelCodeText string // the command line's text
	Alert         string // the countdown and warnings of the NERV layout
}

// Field describes one color of a Palette: the key a theme file uses for it and
// how to reach it. Required fields must be set; the others are derived.
type Field struct {
	Key      string
	Required bool
	Doc      string
	ptr      func(*Palette) *string
}

// Fields lists every color in the order a theme file shows them.
var Fields = []Field{
	{"background", true, "the terminal ground; the text color of a tag", func(p *Palette) *string { return &p.Background }},
	{"text", true, "body text", func(p *Palette) *string { return &p.Text }},
	{"soft", true, "secondary text that still reads as content", func(p *Palette) *string { return &p.Soft }},
	{"muted", true, "descriptions, counts and help text", func(p *Palette) *string { return &p.Muted }},
	{"faint", true, "separators; never carries meaning alone", func(p *Palette) *string { return &p.Faint }},
	{"border", true, "horizontal rules", func(p *Palette) *string { return &p.Border }},
	{"raised", true, "the fill behind a key in the footer", func(p *Palette) *string { return &p.Raised }},
	{"primary", true, "the accent for text: current step, marks, prompts", func(p *Palette) *string { return &p.Primary }},
	{"accent", true, "the fill of the header, the cursor row and notices", func(p *Palette) *string { return &p.Accent }},
	{"on_accent", true, "text drawn on the accent fill", func(p *Palette) *string { return &p.OnAccent }},
	{"panel", true, "the fill behind a details panel", func(p *Palette) *string { return &p.Panel }},
	{"panel_text", true, "text inside a panel", func(p *Palette) *string { return &p.PanelText }},
	{"panel_muted", true, "labels inside a panel", func(p *Palette) *string { return &p.PanelMuted }},
	{"panel_label", true, "a panel's heading", func(p *Palette) *string { return &p.PanelLabel }},

	{"selected_muted", false, "secondary text on the cursor row", func(p *Palette) *string { return &p.SelectedMuted }},
	{"selected_faint", false, "the empty part of a bar on the cursor row", func(p *Palette) *string { return &p.SelectedFaint }},
	{"panel_tone", false, "the halftone dots in a panel's corner", func(p *Palette) *string { return &p.PanelTone }},
	{"panel_track", false, "the rest of a bar inside a panel", func(p *Palette) *string { return &p.PanelTrack }},
	{"panel_code", false, "the fill behind a command line in a panel", func(p *Palette) *string { return &p.PanelCode }},
	{"panel_code_text", false, "the command line's text", func(p *Palette) *string { return &p.PanelCodeText }},
	{"alert", false, "the countdown and warnings of the Evangelion layout", func(p *Palette) *string { return &p.Alert }},
}

// FieldByKey finds a field by its theme file key.
func FieldByKey(key string) (Field, bool) {
	for _, f := range Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

// Get returns the color stored under key.
func (p *Palette) Get(key string) (string, bool) {
	f, ok := FieldByKey(key)
	if !ok {
		return "", false
	}
	return *f.ptr(p), true
}

// Set stores a color under key. It does not validate the color.
func (p *Palette) Set(key, value string) bool {
	f, ok := FieldByKey(key)
	if !ok {
		return false
	}
	*f.ptr(p) = value
	return true
}

// ParseHex reads "#RGB", "#RRGGBB" (the "#" is optional) and returns the three
// channels.
func ParseHex(s string) (r, g, b uint8, err error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return 0, 0, 0, fmt.Errorf("%q is not a color: use #RGB or #RRGGBB", s)
	}
	// Decoding to bytes needs no narrowing conversion.
	channels, perr := hex.DecodeString(h)
	if perr != nil {
		return 0, 0, 0, fmt.Errorf("%q is not a color: use #RGB or #RRGGBB", s)
	}
	return channels[0], channels[1], channels[2], nil
}

// NormalizeHex returns the color as upper-case "#RRGGBB".
func NormalizeHex(s string) (string, error) {
	r, g, b, err := ParseHex(s)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("#%02X%02X%02X", r, g, b), nil
}

// Mix blends a toward b: t=0 is a, t=1 is b. Both must be valid colors; an
// invalid one returns a unchanged so a bad theme never panics.
func Mix(a, b string, t float64) string {
	ar, ag, ab, err := ParseHex(a)
	if err != nil {
		return a
	}
	br, bg, bb, err := ParseHex(b)
	if err != nil {
		return a
	}
	t = math.Max(0, math.Min(1, t))
	mix := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t))
	}
	return fmt.Sprintf("#%02X%02X%02X", mix(ar, br), mix(ag, bg), mix(ab, bb))
}

// Luminance is the WCAG relative luminance of a color, 0 (black) to 1 (white).
func Luminance(s string) (float64, error) {
	r, g, b, err := ParseHex(s)
	if err != nil {
		return 0, err
	}
	lin := func(c uint8) float64 {
		v := float64(c) / 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b), nil
}

// Contrast is the WCAG contrast ratio between two colors, 1 to 21.
func Contrast(a, b string) (float64, error) {
	la, err := Luminance(a)
	if err != nil {
		return 0, err
	}
	lb, err := Luminance(b)
	if err != nil {
		return 0, err
	}
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05), nil
}

// Resolved returns the palette with every derived color filled in and every
// color normalized to "#RRGGBB". Colors that are already set are kept, so a
// theme can still pick each one by hand.
func (p *Palette) Resolved() Palette {
	r := *p
	for _, f := range Fields {
		ptr := f.ptr(&r)
		if n, err := NormalizeHex(*ptr); err == nil {
			*ptr = n
		}
	}
	fill := func(dst *string, v string) {
		if *dst == "" {
			*dst = v
		}
	}
	fill(&r.SelectedMuted, Mix(r.Accent, r.OnAccent, 0.85))
	fill(&r.SelectedFaint, Mix(r.Accent, r.OnAccent, 0.5))
	fill(&r.PanelTone, Mix(r.Panel, r.PanelText, 0.5))
	fill(&r.PanelTrack, Mix(r.Panel, r.PanelText, 0.18))
	fill(&r.PanelCode, r.PanelText)
	fill(&r.PanelCodeText, r.Panel)
	fill(&r.Alert, r.Primary)
	return r
}

// Problems lists what is wrong with the palette: a required color that is
// missing or a color that cannot be read. An empty slice means every color can
// be drawn.
func (p *Palette) Problems() []string {
	var out []string
	for _, f := range Fields {
		v := *f.ptr(p)
		switch {
		case v == "" && f.Required:
			out = append(out, fmt.Sprintf("%s is missing", f.Key))
		case v != "":
			if _, _, _, err := ParseHex(v); err != nil {
				out = append(out, fmt.Sprintf("%s: %v", f.Key, err))
			}
		}
	}
	return out
}

// pair is a foreground and background that must stay legible together.
type pair struct {
	name   string
	fg, bg func(*Palette) string
	min    float64
}

// legibility is what the interface promises: body text reads at WCAG AA, the
// rest at the 3:1 that large or bold text needs. Muted text stays readable on
// the ground; faint text is decoration and is left out.
var legibility = []pair{
	{"text on background", func(p *Palette) string { return p.Text }, func(p *Palette) string { return p.Background }, 4.5},
	{"soft on background", func(p *Palette) string { return p.Soft }, func(p *Palette) string { return p.Background }, 4.5},
	{"muted on background", func(p *Palette) string { return p.Muted }, func(p *Palette) string { return p.Background }, 3},
	{"primary on background", func(p *Palette) string { return p.Primary }, func(p *Palette) string { return p.Background }, 3},
	{"on_accent on accent", func(p *Palette) string { return p.OnAccent }, func(p *Palette) string { return p.Accent }, 4.5},
	{"panel_text on panel", func(p *Palette) string { return p.PanelText }, func(p *Palette) string { return p.Panel }, 4.5},
	{"panel_muted on panel", func(p *Palette) string { return p.PanelMuted }, func(p *Palette) string { return p.Panel }, 3},
	{"panel_label on panel", func(p *Palette) string { return p.PanelLabel }, func(p *Palette) string { return p.Panel }, 3},
}

// Warnings lists the color pairs that are hard to read, such as "text on
// background is 2.1:1, below 4.5:1". The palette must have no Problems.
func (p *Palette) Warnings() []string {
	r := p.Resolved()
	var out []string
	for _, c := range legibility {
		ratio, err := Contrast(c.fg(&r), c.bg(&r))
		if err != nil {
			continue
		}
		if ratio < c.min {
			out = append(out, fmt.Sprintf("%s is %.1f:1, below %.1f:1", c.name, ratio, c.min))
		}
	}
	return out
}
