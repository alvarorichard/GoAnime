package handlers

import (
	"errors"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/util"
)

// HandleThemeRequest runs --list-themes, --set-theme and --new-theme.
func HandleThemeRequest() error {
	return runTheme(util.GlobalThemeRequest, tui.ThemeCatalog(), tui.ActiveThemeName(), os.Stdout)
}

// runTheme is HandleThemeRequest on any catalog and output. active is the
// theme in use, marked in the list.
func runTheme(req *util.ThemeRequest, catalog *themes.Catalog, active string, out io.Writer) error {
	if req == nil {
		return errors.New("no theme command: use --list-themes, --set-theme or --new-theme")
	}
	switch req.Action {
	case util.ThemeList:
		return listThemes(catalog, active, out)
	case util.ThemeSet:
		return setTheme(catalog, req.Name, out)
	case util.ThemeNew:
		return newTheme(catalog, req.Name, req.Base, active, out)
	}
	return fmt.Errorf("unknown theme command %d", req.Action)
}

// variantLabel says how a theme meets the terminal's brightness.
func variantLabel(d themes.Def) string {
	switch {
	case d.Adaptive():
		return "auto"
	case d.Dark != nil:
		return "dark"
	default:
		return "light"
	}
}

func listThemes(catalog *themes.Catalog, active string, out io.Writer) error {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "  NAME\tKIND\tVARIANT\tDESCRIPTION")
	for _, d := range catalog.All() {
		mark := " "
		if d.Name == active {
			mark = "*"
		}
		kind := "built-in"
		if d.Custom {
			kind = "custom"
		}
		_, _ = fmt.Fprintf(tw, "%s %s\t%s\t%s\t%s\n", mark, d.Name, kind, variantLabel(d), d.Description)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(out, "\n* in use. Variant auto follows a dark or light terminal.")

	for _, d := range catalog.All() {
		for _, w := range d.Warnings {
			_, _ = fmt.Fprintf(out, "warning: theme %s: %s\n", d.Name, w)
		}
	}
	for _, p := range catalog.Problems() {
		_, _ = fmt.Fprintf(out, "ignored: %s\n", p.Error())
	}
	if err := catalog.LoadError(); err != nil {
		_, _ = fmt.Fprintf(out, "ignored: %v\n", err)
	}
	if dir, err := catalog.Store().Dir(); err == nil {
		_, _ = fmt.Fprintf(out, "\nYour own themes go in %s\nCreate one with: goanime --new-theme NAME [--theme-base THEME]\n", dir)
	}
	return nil
}

func setTheme(catalog *themes.Catalog, name string, out io.Writer) error {
	name = themes.CanonicalName(name)
	if name != themes.DefaultName {
		if _, ok := catalog.Lookup(name); !ok {
			return &tui.ThemeNotFoundError{Name: name, Available: themeNameList(catalog)}
		}
	}
	if err := catalog.Store().SavePreference(name); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "Theme %s saved. It applies the next time GoAnime starts.\n", name)
	if env := tui.ResolveThemeName(os.Environ()); env != "" && env != name {
		_, _ = fmt.Fprintf(out, "GOANIME_THEME=%s is set and wins over the saved theme.\n", env)
	}
	return nil
}

func newTheme(catalog *themes.Catalog, name, base, active string, out io.Writer) error {
	name = themes.CanonicalName(name)
	if err := themes.ValidateName(name); err != nil {
		return err
	}
	if base == "" {
		base = active
	}
	def, ok := catalog.Lookup(base)
	if !ok {
		return &tui.ThemeNotFoundError{Name: base, Available: themeNameList(catalog)}
	}
	pal, dark := def.Palette(true)
	from := ""
	if !def.Custom {
		from = def.Name
	}
	path, err := catalog.Store().Create(name, themes.NewFile(name, "", from, dark, &pal))
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "Created %s from %s.\nEdit the colors, then use it with: goanime --theme %s\nInside GoAnime, press F3 to pick it and r to reload the files.\n", path, def.Name, name)
	return nil
}

func themeNameList(catalog *themes.Catalog) []string {
	var names []string
	for _, d := range catalog.All() {
		names = append(names, d.Name)
	}
	return names
}
