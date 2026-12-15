package util

import "errors"

// ThemeAction is what a theme flag asks GoAnime to do before it exits.
type ThemeAction int

const (
	// ThemeList prints the themes (--list-themes).
	ThemeList ThemeAction = iota + 1
	// ThemeSet saves a theme as the default (--set-theme NAME).
	ThemeSet
	// ThemeNew writes a theme file to edit (--new-theme NAME).
	ThemeNew
)

// ThemeRequest is what --list-themes, --set-theme and --new-theme ask for.
type ThemeRequest struct {
	Action ThemeAction
	Name   string // the theme to save, or the name of the file to create
	Base   string // with ThemeNew: the theme the file starts from; empty for the one in use
}

// GlobalThemeRequest is the request FlagParser stored for ErrThemeRequested.
var GlobalThemeRequest *ThemeRequest

// ErrThemeRequested tells main that a theme flag asked for work of its own.
var ErrThemeRequested = errors.New("theme command requested")

// themeRequestFrom turns the flags into a request. It is nil when none of the
// three actions was given. Two actions at once are refused, and --theme-base
// only means something with --new-theme.
func themeRequestFrom(list bool, set, newName, base string) (*ThemeRequest, error) {
	actions := 0
	for _, on := range []bool{list, set != "", newName != ""} {
		if on {
			actions++
		}
	}
	if actions > 1 {
		return nil, errors.New("use only one of --list-themes, --set-theme and --new-theme")
	}
	if base != "" && newName == "" {
		return nil, errors.New("--theme-base only goes with --new-theme")
	}
	switch {
	case list:
		return &ThemeRequest{Action: ThemeList}, nil
	case set != "":
		return &ThemeRequest{Action: ThemeSet, Name: set}, nil
	case newName != "":
		return &ThemeRequest{Action: ThemeNew, Name: newName, Base: base}, nil
	}
	return nil, nil //nolint:nilnil // no theme action asked is the normal case
}
