package util

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alvarorichard/Goanime/v2/internal/themes"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
)

// themeCases is shared by the unit test and the metatest of themeRequestFrom.
var themeCases = []struct {
	name    string
	list    bool
	set     string
	newName string
	base    string
	want    *ThemeRequest
	wantErr string
}{
	{name: "nothing asked"},
	{name: "list", list: true, want: &ThemeRequest{Action: ThemeList}},
	{name: "set", set: "nord", want: &ThemeRequest{Action: ThemeSet, Name: "nord"}},
	{name: "new", newName: "mine", want: &ThemeRequest{Action: ThemeNew, Name: "mine"}},
	{name: "new with a base", newName: "mine", base: "dracula", want: &ThemeRequest{Action: ThemeNew, Name: "mine", Base: "dracula"}},
	{name: "list and set", list: true, set: "nord", wantErr: "only one of"},
	{name: "list and new", list: true, newName: "mine", wantErr: "only one of"},
	{name: "set and new", set: "nord", newName: "mine", wantErr: "only one of"},
	{name: "all three", list: true, set: "a", newName: "b", wantErr: "only one of"},
	{name: "base alone", base: "nord", wantErr: "--theme-base only goes with --new-theme"},
	{name: "base with set", set: "nord", base: "dracula", wantErr: "--theme-base only goes with --new-theme"},
	{name: "base with list", list: true, base: "dracula", wantErr: "--theme-base only goes with --new-theme"},
}

type themeReqFn func(list bool, set, newName, base string) (*ThemeRequest, error)

func themeViolations(fn themeReqFn) []string {
	var out []string
	for _, tc := range themeCases {
		got, err := fn(tc.list, tc.set, tc.newName, tc.base)
		switch {
		case tc.wantErr != "" && err == nil:
			out = append(out, "accepts: "+tc.name)
		case tc.wantErr != "" && !contains(err.Error(), tc.wantErr):
			out = append(out, "wrong reason: "+tc.name)
		case tc.wantErr == "" && err != nil:
			out = append(out, "rejects: "+tc.name)
		case tc.wantErr == "" && !sameRequest(got, tc.want):
			out = append(out, "wrong request: "+tc.name)
		}
	}
	return out
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func sameRequest(a, b *ThemeRequest) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func TestThemeRequestFrom(t *testing.T) {
	assert.Empty(t, themeViolations(themeRequestFrom))
}

func TestThemeRequestFromMeta(t *testing.T) {
	mutants := map[string]themeReqFn{
		"allows two actions": func(list bool, set, newName, base string) (*ThemeRequest, error) {
			if list && set != "" {
				return &ThemeRequest{Action: ThemeList}, nil
			}
			return themeRequestFrom(list, set, newName, base)
		},
		"allows a stray base": func(list bool, set, newName, base string) (*ThemeRequest, error) {
			return themeRequestFrom(list, set, newName, "")
		},
		"drops the base": func(list bool, set, newName, base string) (*ThemeRequest, error) {
			r, err := themeRequestFrom(list, set, newName, base)
			if r != nil {
				r.Base = ""
			}
			return r, err
		},
		"drops the name": func(list bool, set, newName, base string) (*ThemeRequest, error) {
			r, err := themeRequestFrom(list, set, newName, base)
			if r != nil {
				r.Name = ""
			}
			return r, err
		},
		"always asks for the list": func(list bool, set, newName, base string) (*ThemeRequest, error) {
			r, err := themeRequestFrom(list, set, newName, base)
			if r == nil && err == nil {
				return &ThemeRequest{Action: ThemeList}, nil
			}
			return r, err
		},
		"set taken for new": func(list bool, set, newName, base string) (*ThemeRequest, error) {
			r, err := themeRequestFrom(list, set, newName, base)
			if r != nil && r.Action == ThemeSet {
				r.Action = ThemeNew
			}
			return r, err
		},
		"new ignored": func(list bool, set, newName, base string) (*ThemeRequest, error) {
			return themeRequestFrom(list, set, "", base)
		},
	}
	for name, fn := range mutants {
		assert.NotEmpty(t, themeViolations(fn), "mutant not caught: "+name)
	}
}

func parseThemeArgs(t *testing.T, args ...string) (string, error) {
	t.Helper()
	snapshotOsArgs(t)
	snapshotGlobalRequest(t)
	GlobalThemeRequest = nil
	t.Cleanup(func() { GlobalThemeRequest = nil })
	os.Args = append([]string{"goanime"}, args...)
	return FlagParser()
}

func TestFlagParserThemeCommands(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want ThemeRequest
	}{
		"--list-themes":       {[]string{"--list-themes"}, ThemeRequest{Action: ThemeList}},
		"--set-theme":         {[]string{"--set-theme", "nord"}, ThemeRequest{Action: ThemeSet, Name: "nord"}},
		"--new-theme":         {[]string{"--new-theme", "mine"}, ThemeRequest{Action: ThemeNew, Name: "mine"}},
		"--new-theme on base": {[]string{"--new-theme", "mine", "--theme-base", "dracula"}, ThemeRequest{Action: ThemeNew, Name: "mine", Base: "dracula"}},
	} {
		t.Run(name, func(t *testing.T) {
			title, err := parseThemeArgs(t, tc.args...)
			require.ErrorIs(t, err, ErrThemeRequested)
			assert.Empty(t, title)
			require.NotNil(t, GlobalThemeRequest)
			assert.Equal(t, tc.want, *GlobalThemeRequest)
		})
	}
}

func TestFlagParserThemeFlagErrors(t *testing.T) {
	_, err := parseThemeArgs(t, "--list-themes", "--set-theme", "nord")
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrThemeRequested)
	assert.Nil(t, GlobalThemeRequest)

	_, err = parseThemeArgs(t, "--theme-base", "nord")
	require.Error(t, err)
}

func TestFlagParserThemeFlagSelectsTheThemeForThisRun(t *testing.T) {
	before := tui.ActiveThemeName()
	tui.SetThemeCatalog(themes.NewCatalog(themes.Store{FS: themes.NewMemFS(), ConfigDir: func() (string, error) { return "cfg", nil }}))
	t.Cleanup(func() {
		_ = tui.SetActiveTheme(before)
		tui.SetThemeCatalog(nil)
	})

	_, err := parseThemeArgs(t, "--theme", "nord", "naruto")
	require.NoError(t, err)
	assert.Equal(t, "nord", tui.ActiveThemeName())

	_, err = parseThemeArgs(t, "--theme", "nordic", "naruto")
	var nf *tui.ThemeNotFoundError
	require.ErrorAs(t, err, &nf)
	assert.Equal(t, "nord", tui.ActiveThemeName(), "a wrong name changes nothing")

	// With --list-themes the flag marks which theme the list shows as in use.
	_, err = parseThemeArgs(t, "--theme", "gruvbox", "--list-themes")
	require.ErrorIs(t, err, ErrThemeRequested)
	assert.Equal(t, "gruvbox", tui.ActiveThemeName())
}
