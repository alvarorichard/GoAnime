package tui

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
)

// The theme the process draws with. Every screen builds its styles from
// CurrentTheme, so changing the active theme re-colors whatever is drawn next:
// the home screen rebuilds its styles on the spot (see applyTheme), and every
// screen opened afterwards starts with it. Nothing needs a restart.

var (
	activeMu   sync.RWMutex
	activeName = themes.DefaultName

	catalogMu  sync.Mutex
	catalogVal *themes.Catalog
)

// ThemeCatalog is the list of themes in use, read from the user's theme folder
// the first time it is needed. The default theme never touches the disk.
func ThemeCatalog() *themes.Catalog {
	catalogMu.Lock()
	defer catalogMu.Unlock()
	if catalogVal == nil {
		catalogVal = themes.NewCatalog(themes.DefaultStore())
	}
	return catalogVal
}

// SetThemeCatalog replaces the catalog; tests use it to run on a fake store.
func SetThemeCatalog(c *themes.Catalog) {
	catalogMu.Lock()
	defer catalogMu.Unlock()
	catalogVal = c
}

// ActiveThemeName is the name of the theme in use.
func ActiveThemeName() string {
	activeMu.RLock()
	defer activeMu.RUnlock()
	return activeName
}

// ActiveThemeDef is the theme in use. A name the catalog no longer knows (its
// file was deleted) falls back to the default instead of failing.
func ActiveThemeDef() themes.Def {
	name := ActiveThemeName()
	if name == themes.DefaultName {
		return themes.Builtin()[0]
	}
	if def, ok := ThemeCatalog().Lookup(name); ok {
		return def
	}
	return themes.Builtin()[0]
}

// ThemeNotFoundError says which theme was asked for and which exist.
type ThemeNotFoundError struct {
	Name      string
	Available []string
}

func (e *ThemeNotFoundError) Error() string {
	return fmt.Sprintf("unknown theme %q (available: %s)", e.Name, strings.Join(e.Available, ", "))
}

// themeNames lists every theme name in the catalog.
func themeNames(c *themes.Catalog) []string {
	all := c.All()
	names := make([]string, len(all))
	for i, d := range all {
		names[i] = d.Name
	}
	return names
}

// SetActiveTheme switches the process to a theme by name for this run. It does
// not save the choice.
func SetActiveTheme(name string) error {
	name = themes.CanonicalName(name)
	if name == "" {
		name = themes.DefaultName
	}
	if name != themes.DefaultName {
		c := ThemeCatalog()
		if _, ok := c.Lookup(name); !ok {
			return &ThemeNotFoundError{Name: name, Available: themeNames(c)}
		}
	}
	activeMu.Lock()
	activeName = name
	activeMu.Unlock()
	return nil
}

// ThemeIsDark reports whether the theme in use draws on a dark ground. For a
// theme that follows the terminal it is the terminal's brightness; a theme with
// a single palette says which it is. Widgets that pick their own base styles
// (the search box, the forms) use it so they match the colors around them.
func ThemeIsDark() bool {
	_, dark := ActiveThemeDef().Palette(IsDark())
	return dark
}

// ResolveThemeName reads GOANIME_THEME as a theme name. "light", "dark",
// "auto" and an empty value are not names: they choose the terminal's
// brightness (see ResolveIsDark).
func ResolveThemeName(env []string) string {
	for _, item := range env {
		value, ok := strings.CutPrefix(item, "GOANIME_THEME=")
		if !ok {
			continue
		}
		value = themes.CanonicalName(value)
		switch value {
		case "", "auto", "light", "dark":
			return ""
		}
		return value
	}
	return ""
}

// ChooseTheme picks the theme for startup. The environment wins over the saved
// choice, which wins over the default. exists says whether a name is usable; a
// name that is not is skipped and reported in notes, so a typo or a deleted
// file never leaves the user without a theme.
func ChooseTheme(envName, saved string, exists func(string) bool) (name string, notes []string) {
	for _, c := range []struct{ from, name string }{{"GOANIME_THEME", envName}, {"the saved theme", saved}} {
		if c.name == "" {
			continue
		}
		if c.name == themes.DefaultName || exists(c.name) {
			return c.name, notes
		}
		notes = append(notes, fmt.Sprintf("%s %q was not found; using the next choice", c.from, c.name))
	}
	return themes.DefaultName, notes
}

// LoadTheme sets the theme at startup from GOANIME_THEME and the saved choice.
// It returns warnings to show once; none of them stops GoAnime from starting.
func LoadTheme() []string {
	return loadThemeWith(os.Environ(), ThemeCatalog())
}

func loadThemeWith(env []string, c *themes.Catalog) []string {
	var warnings []string
	if err := c.LoadError(); err != nil {
		warnings = append(warnings, err.Error())
	}
	for _, p := range c.Problems() {
		warnings = append(warnings, "theme file ignored: "+p.Error())
	}
	saved, err := c.Store().LoadPreference()
	if err != nil {
		warnings = append(warnings, err.Error())
	}
	name, notes := ChooseTheme(ResolveThemeName(env), saved, func(n string) bool {
		_, ok := c.Lookup(n)
		return ok
	})
	warnings = append(warnings, notes...)
	activeMu.Lock()
	activeName = name
	activeMu.Unlock()
	return warnings
}
