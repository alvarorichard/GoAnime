package tui

import (
	"charm.land/lipgloss/v2"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
)

// Theme contains the shared visual language for GoAnime's interactive screens.
//
// It follows goanime.online: an ink ground, paper panels, crimson as the only
// accent, square corners and hard shadows. On a dark terminal the values are
// the site's own; on a light one the panel turns to ink so it still stands
// out, and crimson replaces the light accent, which is too faint on white.
//
// Contrast on the ink ground: text 16:1, soft 12:1, muted 6.4:1, primary
// 6.6:1, white on crimson 8.1:1. On paper: ink-soft 8.8:1, crimson 6.8:1.
type Theme struct {
	Text    lipgloss.Style // body text
	Soft    lipgloss.Style // secondary text that still reads as content
	Muted   lipgloss.Style // descriptions, counts and help text
	Faint   lipgloss.Style // separators; never carries meaning alone
	Primary lipgloss.Style // the accent for text: current step, marks, prompts

	Header lipgloss.Style // the GOANIME block
	Gloss  lipgloss.Style // the katakana beside a label
	Border lipgloss.Style // horizontal rules
	Keycap lipgloss.Style // a key in the footer
	Footer lipgloss.Style // what a key does

	Selected      lipgloss.Style // the cursor row, filled in crimson
	SelectedMuted lipgloss.Style // secondary text on the cursor row
	SelectedFaint lipgloss.Style // the empty part of a bar on the cursor row
	FilterMatch   lipgloss.Style // matched characters while filtering
	Tag           lipgloss.Style // a badge such as FILLER, inverted against the ground
	Notice        lipgloss.Style // the "!" block before a notice

	Panel      lipgloss.Style // the paper fill behind a panel
	PanelLabel lipgloss.Style // a panel's heading
	PanelText  lipgloss.Style
	PanelMuted lipgloss.Style // labels inside a panel
	PanelValue lipgloss.Style // values inside a panel
	PanelTone  lipgloss.Style // the halftone dots in a panel's corner
	PanelCode  lipgloss.Style // a command line set inside a panel
	PanelBar   lipgloss.Style // the filled part of a bar inside a panel
	PanelTrack lipgloss.Style // the rest of a bar inside a panel
	Shadow     lipgloss.Style // the hard shadow under a panel

	Meter      lipgloss.Style // the filled part of a bar
	MeterEmpty lipgloss.Style // the rest of a bar

	NERV       bool           // draw the NERV layout (Evangelion themes)
	Classic    bool           // the original NERV layout, with all its ornament
	Alert      lipgloss.Style // the countdown and its banner, inside a panel
	NERVBorder lipgloss.Style // the frame of a NERV panel
}

// NewTheme builds the deterministic light or dark GoAnime theme.
func NewTheme(isDark bool) Theme {
	p, _ := themes.Builtin()[0].Palette(isDark)
	return BuildTheme(&p)
}

// BuildTheme turns a resolved palette into the styles every screen draws with.
// Every theme, built-in or written by the user, goes through here, so a color
// the palette sets reaches every screen the same way.
func BuildTheme(p *themes.Palette) Theme {
	c := func(s string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(s)) }
	onPanel := lipgloss.NewStyle().Background(lipgloss.Color(p.Panel))
	onAccent := lipgloss.NewStyle().Background(lipgloss.Color(p.Accent))
	primary := lipgloss.Color(p.Primary)

	return Theme{
		Text:    c(p.Text),
		Soft:    c(p.Soft),
		Muted:   c(p.Muted),
		Faint:   c(p.Faint),
		Primary: c(p.Primary).Bold(true),

		Header: onAccent.Foreground(lipgloss.Color(p.OnAccent)).Bold(true).Padding(0, 1),
		Gloss:  c(p.Muted),
		Border: c(p.Border),
		Keycap: c(p.Soft).Background(lipgloss.Color(p.Raised)).Padding(0, 1),
		Footer: c(p.Muted),

		Selected:      onAccent.Foreground(lipgloss.Color(p.OnAccent)).Bold(true),
		SelectedMuted: onAccent.Foreground(lipgloss.Color(p.SelectedMuted)),
		SelectedFaint: onAccent.Foreground(lipgloss.Color(p.SelectedFaint)),
		FilterMatch:   lipgloss.NewStyle().Foreground(primary).Underline(true),
		Tag:           c(p.Background).Background(lipgloss.Color(p.Text)).Bold(true).Padding(0, 1),
		Notice:        onAccent.Foreground(lipgloss.Color(p.OnAccent)).Bold(true).Padding(0, 1),

		Panel:      onPanel.Foreground(lipgloss.Color(p.PanelText)).Padding(1, 2),
		PanelLabel: onPanel.Foreground(lipgloss.Color(p.PanelLabel)).Bold(true),
		PanelText:  onPanel.Foreground(lipgloss.Color(p.PanelText)),
		PanelMuted: onPanel.Foreground(lipgloss.Color(p.PanelMuted)),
		PanelValue: onPanel.Foreground(lipgloss.Color(p.PanelText)).Bold(true),
		PanelTone:  onPanel.Foreground(lipgloss.Color(p.PanelTone)),
		PanelCode:  c(p.PanelCodeText).Background(lipgloss.Color(p.PanelCode)),
		PanelBar:   onPanel.Foreground(lipgloss.Color(p.PanelLabel)),
		PanelTrack: onPanel.Foreground(lipgloss.Color(p.PanelTrack)),
		Shadow:     c(p.Accent),

		Meter:      c(p.Primary),
		MeterEmpty: c(p.Border),

		Alert:      onPanel.Foreground(lipgloss.Color(p.Alert)).Bold(true),
		NERVBorder: onPanel.Foreground(lipgloss.Color(p.Border)),
	}
}
