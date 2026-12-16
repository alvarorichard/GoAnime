package themes

// DefaultName is the theme GoAnime starts with: the palette of goanime.online,
// dark or light to follow the terminal.
const DefaultName = "goanime"

// DecorNERV draws the layout of the Evangelion control room: framed panels,
// warning stripes and the battery countdown.
const DecorNERV = "nerv"

// DecorNERVClassic is the first Evangelion layout, kept beside the quiet one:
// heavy frames, warning stripes, the monitor around the body, the launch
// sequence and the Japanese captions.
const DecorNERVClassic = "nerv-classic"

// Def is one theme: a name and the palette it draws with.
//
// A theme with both palettes follows the terminal (Dark on a dark terminal,
// Light on a light one). A theme with one palette keeps it on either terminal.
type Def struct {
	Name        string
	Description string
	Custom      bool   // read from a file the user wrote
	Path        string // that file; empty for a built-in
	Decor       string // "", DecorNERV or DecorNERVClassic
	Dark        *Palette
	Light       *Palette
	// Warnings lists color pairs of a custom theme that are hard to read.
	Warnings []string
}

// Adaptive reports whether the theme follows the terminal's brightness.
func (d Def) Adaptive() bool { return d.Dark != nil && d.Light != nil }

// Palette picks the palette for a terminal and reports whether it is dark.
// A single-palette theme ignores isDark. The palette comes back resolved.
func (d Def) Palette(isDark bool) (p Palette, dark bool) {
	switch {
	case d.Dark != nil && d.Light != nil:
		if isDark {
			return d.Dark.Resolved(), true
		}
		return d.Light.Resolved(), false
	case d.Dark != nil:
		return d.Dark.Resolved(), true
	case d.Light != nil:
		return d.Light.Resolved(), false
	}
	// A theme with no palette cannot be built through this package, but fall
	// back to the default instead of drawing nothing.
	return defaultDef().Palette(isDark)
}

// defaultDef is the goanime theme, kept apart so Palette can fall back to it.
func defaultDef() Def {
	return Def{
		Name:        DefaultName,
		Description: "ink, paper and crimson, as on goanime.online; follows a dark or light terminal",
		Dark: &Palette{
			Background: "#0B0B0E", Text: "#E6EBF0", Soft: "#C9CED6", Muted: "#8E93A0", Faint: "#4A4A56",
			Border: "#34343F", Raised: "#17171D", Primary: "#FF5C70", Accent: "#A3001F", OnAccent: "#FFFFFF",
			Panel: "#F5F7FA", PanelText: "#0B0B0E", PanelMuted: "#3A3F47", PanelLabel: "#A3001F",
			SelectedMuted: "#FFD9DF", SelectedFaint: "#D9707F", PanelTone: "#9AA3AD", PanelTrack: "#C9CED6",
			PanelCode: "#0B0B0E", PanelCodeText: "#E6EBF0",
		},
		Light: &Palette{
			Background: "#E6EBF0", Text: "#0B0B0E", Soft: "#3A3F47", Muted: "#5B606B", Faint: "#A9AEB8",
			Border: "#C9CED6", Raised: "#E6EBF0", Primary: "#A3001F", Accent: "#A3001F", OnAccent: "#FFFFFF",
			Panel: "#111116", PanelText: "#E6EBF0", PanelMuted: "#A9AEB8", PanelLabel: "#FF5C70",
			SelectedMuted: "#FFD9DF", SelectedFaint: "#D9707F", PanelTone: "#3A3F47", PanelTrack: "#34343F",
			PanelCode: "#24242C", PanelCodeText: "#E6EBF0",
		},
	}
}

// Builtin lists the themes that ship with GoAnime, default first.
func Builtin() []Def {
	defs := []Def{
		defaultDef(),
		{
			Name:        "high-contrast",
			Description: "black and white with a yellow accent; follows a dark or light terminal",
			Dark: &Palette{
				Background: "#000000", Text: "#FFFFFF", Soft: "#F2F2F2", Muted: "#CFCFCF", Faint: "#8C8C8C",
				Border: "#6B6B6B", Raised: "#262626", Primary: "#FFD400", Accent: "#FFD400", OnAccent: "#000000",
				Panel: "#FFFFFF", PanelText: "#000000", PanelMuted: "#333333", PanelLabel: "#8A0000",
			},
			Light: &Palette{
				Background: "#FFFFFF", Text: "#000000", Soft: "#1A1A1A", Muted: "#404040", Faint: "#8C8C8C",
				Border: "#6B6B6B", Raised: "#E0E0E0", Primary: "#8A0000", Accent: "#8A0000", OnAccent: "#FFFFFF",
				Panel: "#000000", PanelText: "#FFFFFF", PanelMuted: "#D0D0D0", PanelLabel: "#FFD400",
			},
		},
		{
			Name:        "dracula",
			Description: "purple and pink on a blue-gray ground",
			Dark: &Palette{
				Background: "#282A36", Text: "#F8F8F2", Soft: "#D5D7E5", Muted: "#A4ABCF", Faint: "#565B77",
				Border: "#44475A", Raised: "#343746", Primary: "#FF79C6", Accent: "#BD93F9", OnAccent: "#282A36",
				Panel: "#343746", PanelText: "#F8F8F2", PanelMuted: "#A4ABCF", PanelLabel: "#FF79C6",
			},
		},
		{
			Name:        "nord",
			Description: "cool blues on a slate ground",
			Dark: &Palette{
				Background: "#2E3440", Text: "#ECEFF4", Soft: "#D8DEE9", Muted: "#A3AEC2", Faint: "#4C566A",
				Border: "#3B4252", Raised: "#434C5E", Primary: "#88C0D0", Accent: "#81A1C1", OnAccent: "#2E3440",
				Panel: "#3B4252", PanelText: "#ECEFF4", PanelMuted: "#A3AEC2", PanelLabel: "#88C0D0",
			},
		},
		{
			Name:        "gruvbox",
			Description: "warm retro tones on a dark brown ground",
			Dark: &Palette{
				Background: "#282828", Text: "#EBDBB2", Soft: "#D5C4A1", Muted: "#A89984", Faint: "#665C54",
				Border: "#3C3836", Raised: "#504945", Primary: "#FABD2F", Accent: "#D79921", OnAccent: "#282828",
				Panel: "#3C3836", PanelText: "#EBDBB2", PanelMuted: "#A89984", PanelLabel: "#FABD2F",
			},
		},
		{
			Name:        "catppuccin",
			Description: "soft pastels on a deep violet ground (Mocha)",
			Dark: &Palette{
				Background: "#1E1E2E", Text: "#CDD6F4", Soft: "#BAC2DE", Muted: "#A6ADC8", Faint: "#585B70",
				Border: "#313244", Raised: "#45475A", Primary: "#F38BA8", Accent: "#CBA6F7", OnAccent: "#1E1E2E",
				Panel: "#313244", PanelText: "#CDD6F4", PanelMuted: "#A6ADC8", PanelLabel: "#F5C2E7",
			},
		},
		{
			Name:        "tokyo-night",
			Description: "blue and violet on a night-blue ground",
			Dark: &Palette{
				Background: "#1A1B26", Text: "#C0CAF5", Soft: "#A9B1D6", Muted: "#8089B3", Faint: "#414868",
				Border: "#292E42", Raised: "#292E42", Primary: "#7AA2F7", Accent: "#7AA2F7", OnAccent: "#1A1B26",
				Panel: "#24283B", PanelText: "#C0CAF5", PanelMuted: "#8089B3", PanelLabel: "#BB9AF7",
			},
		},
		{
			Name:        "solarized-dark",
			Description: "Solarized on its dark teal ground",
			Dark: &Palette{
				Background: "#002B36", Text: "#EEE8D5", Soft: "#93A1A1", Muted: "#839496", Faint: "#586E75",
				Border: "#073642", Raised: "#073642", Primary: "#B58900", Accent: "#2AA198", OnAccent: "#002B36",
				Panel: "#073642", PanelText: "#EEE8D5", PanelMuted: "#93A1A1", PanelLabel: "#B58900",
			},
		},
		{
			Name:        "solarized-light",
			Description: "Solarized on its cream ground",
			Light: &Palette{
				Background: "#FDF6E3", Text: "#073642", Soft: "#586E75", Muted: "#657B83", Faint: "#93A1A1",
				Border: "#EEE8D5", Raised: "#EEE8D5", Primary: "#CB4B16", Accent: "#1F6F8B", OnAccent: "#FDF6E3",
				Panel: "#073642", PanelText: "#EEE8D5", PanelMuted: "#93A1A1", PanelLabel: "#B58900",
			},
		},
	}
	return append(defs, evangelionThemes()...)
}

// evangelionThemes are the three units in the quiet layout and in the original.
func evangelionThemes() []Def {
	return []Def{
		{
			Name:        "evangelion",
			Description: "NERV control room: orange on black, NERV layout",
			Decor:       DecorNERV,
			Dark: &Palette{
				Background: "#060405", Text: "#F4E8DC", Soft: "#D9CCC0", Muted: "#A39389", Faint: "#5F4A3A",
				Border: "#8A4A14", Raised: "#2A1606", Primary: "#F08724", Accent: "#F08724", OnAccent: "#0A0503",
				Panel: "#140A05", PanelText: "#F4E8DC", PanelMuted: "#B89B82", PanelLabel: "#D9CCC0",
				SelectedMuted: "#3A1C02", SelectedFaint: "#8A4A10", PanelTone: "#7A4312", PanelTrack: "#3D2208",
				PanelCode: "#F08724", PanelCodeText: "#0A0503", Alert: "#FF2A1F",
			},
		},
		{
			Name:        "evangelion-unit01",
			Description: "Unit-01: violet armor with neon green, NERV layout",
			Decor:       DecorNERV,
			Dark: &Palette{
				Background: "#0D0815", Text: "#EDE8F7", Soft: "#CFC5E3", Muted: "#9C8FBD", Faint: "#4A3D6B",
				Border: "#5B3A9B", Raised: "#22153C", Primary: "#9BE564", Accent: "#9BE564", OnAccent: "#160A2B",
				Panel: "#1A1030", PanelText: "#EDE8F7", PanelMuted: "#A99BCB", PanelLabel: "#CFC5E3",
				SelectedMuted: "#2E1757", SelectedFaint: "#4F7D2A", PanelTone: "#5B3A9B", PanelTrack: "#34215C",
				PanelCode: "#9BE564", PanelCodeText: "#160A2B", Alert: "#FF5A3C",
			},
		},
		{
			Name:        "evangelion-unit02",
			Description: "Unit-02: signal red on black, NERV layout",
			Decor:       DecorNERV,
			Dark: &Palette{
				Background: "#0F0405", Text: "#F7EAE4", Soft: "#E0CBC3", Muted: "#AD918A", Faint: "#64403B",
				Border: "#8C1D18", Raised: "#2E0B0A", Primary: "#FF6A45", Accent: "#D31914", OnAccent: "#FFFFFF",
				Panel: "#1C0807", PanelText: "#F7EAE4", PanelMuted: "#C0A099", PanelLabel: "#E0CBC3",
				SelectedMuted: "#FFD9D2", SelectedFaint: "#F08A80", PanelTone: "#8C1D18", PanelTrack: "#47100D",
				PanelCode: "#F3D76A", PanelCodeText: "#1C0807", Alert: "#FF4A35",
			},
		},
		{
			Name:        "evangelion-classic",
			Description: "NERV control room, the original layout: stripes, monitor frame, launch sequence, mint telemetry",
			Decor:       DecorNERVClassic,
			Dark: &Palette{
				Background: "#060405", Text: "#F4E8DC", Soft: "#D9CCC0", Muted: "#A39389", Faint: "#5F4A3A",
				Border: "#8A4A14", Raised: "#2A1606", Primary: "#F08724", Accent: "#F08724", OnAccent: "#0A0503",
				Panel: "#140A05", PanelText: "#F4E8DC", PanelMuted: "#B89B82", PanelLabel: "#5EE39B",
				SelectedMuted: "#3A1C02", SelectedFaint: "#8A4A10", PanelTone: "#7A4312", PanelTrack: "#3D2208",
				PanelCode: "#F08724", PanelCodeText: "#0A0503", Alert: "#FF2A1F",
			},
		},
		{
			Name:        "evangelion-01-classic",
			Description: "Unit-01, the original layout: violet armor with neon green and orange telemetry",
			Decor:       DecorNERVClassic,
			Dark: &Palette{
				Background: "#0D0815", Text: "#EDE8F7", Soft: "#CFC5E3", Muted: "#9C8FBD", Faint: "#4A3D6B",
				Border: "#5B3A9B", Raised: "#22153C", Primary: "#9BE564", Accent: "#9BE564", OnAccent: "#160A2B",
				Panel: "#1A1030", PanelText: "#EDE8F7", PanelMuted: "#A99BCB", PanelLabel: "#FF9A3C",
				SelectedMuted: "#2E1757", SelectedFaint: "#4F7D2A", PanelTone: "#5B3A9B", PanelTrack: "#34215C",
				PanelCode: "#9BE564", PanelCodeText: "#160A2B", Alert: "#FF5A3C",
			},
		},
		{
			Name:        "evangelion-02-classic",
			Description: "Unit-02, the original layout: signal red with warning yellow",
			Decor:       DecorNERVClassic,
			Dark: &Palette{
				Background: "#0F0405", Text: "#F7EAE4", Soft: "#E0CBC3", Muted: "#AD918A", Faint: "#64403B",
				Border: "#8C1D18", Raised: "#2E0B0A", Primary: "#FF6A45", Accent: "#D31914", OnAccent: "#FFFFFF",
				Panel: "#1C0807", PanelText: "#F7EAE4", PanelMuted: "#C0A099", PanelLabel: "#F3D76A",
				SelectedMuted: "#FFD9D2", SelectedFaint: "#F08A80", PanelTone: "#8C1D18", PanelTrack: "#47100D",
				PanelCode: "#F3D76A", PanelCodeText: "#1C0807", Alert: "#FF4A35",
			},
		},
	}
}

// IsBuiltin reports whether name is one of the built-in themes.
func IsBuiltin(name string) bool {
	for _, d := range Builtin() {
		if d.Name == name {
			return true
		}
	}
	return false
}
