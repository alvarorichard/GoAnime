package themes

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const cfgRoot = "cfg"

func testStore(fsys FS) Store {
	return Store{FS: fsys, ConfigDir: func() (string, error) { return cfgRoot, nil }}
}

func themePath(file string) string { return filepath.Join(cfgRoot, "goanime", "themes", file) }
func prefPath() string             { return filepath.Join(cfgRoot, "goanime", "theme.json") }

func goodFile(name string) []byte {
	pal := Builtin()[3].Dark.Resolved()
	return NewFile(name, "", "nord", true, &pal)
}

func TestStorePaths(t *testing.T) {
	t.Parallel()
	s := testStore(NewMemFS())
	dir, err := s.Dir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("cfg", "goanime", "themes"), dir)
	path, err := s.PreferencePath()
	require.NoError(t, err)
	assert.Equal(t, prefPath(), path)
	file, err := s.FilePath("mine")
	require.NoError(t, err)
	assert.Equal(t, themePath("mine.json"), file)
	_, err = s.FilePath("Bad Name")
	assert.Error(t, err)

	boom := errors.New("no home")
	broken := Store{FS: NewMemFS(), ConfigDir: func() (string, error) { return "", boom }}
	_, err = broken.Dir()
	assert.ErrorIs(t, err, boom)
	_, err = broken.PreferencePath()
	assert.ErrorIs(t, err, boom)
	_, err = broken.FilePath("x")
	assert.ErrorIs(t, err, boom)
	_, err = broken.LoadPreference()
	assert.ErrorIs(t, err, boom)
	assert.ErrorIs(t, broken.SavePreference("x"), boom)
	_, _, err = broken.LoadCustom()
	assert.ErrorIs(t, err, boom)
	_, err = broken.Create("x", nil)
	assert.ErrorIs(t, err, boom)

	_, err = Store{FS: NewMemFS()}.Dir()
	assert.Error(t, err, "no ConfigDir at all")
}

func TestPreferenceRoundTrip(t *testing.T) {
	t.Parallel()
	fsys := NewMemFS()
	s := testStore(fsys)

	name, err := s.LoadPreference()
	require.NoError(t, err)
	assert.Empty(t, name, "nothing chosen yet is not an error")

	require.NoError(t, s.SavePreference("nord"))
	name, err = s.LoadPreference()
	require.NoError(t, err)
	assert.Equal(t, "nord", name)
	assert.Contains(t, string(fsys.Files[prefPath()]), `"version":1`)

	fsys.Files[prefPath()] = []byte(`{"version":1,"theme":"  DrAcUlA "}`)
	name, err = s.LoadPreference()
	require.NoError(t, err)
	assert.Equal(t, "dracula", name, "the saved name is canonicalized")
}

func TestPreferenceFailures(t *testing.T) {
	t.Parallel()
	fsys := NewMemFS()
	s := testStore(fsys)

	fsys.Files[prefPath()] = []byte(`{not json`)
	_, err := s.LoadPreference()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is not valid")

	fsys.Files[prefPath()] = []byte(`{"version":9,"theme":"nord"}`)
	_, err = s.LoadPreference()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "version 9")

	boom := errors.New("disk on fire")
	fsys.ReadErr[prefPath()] = boom
	_, err = s.LoadPreference()
	assert.ErrorIs(t, err, boom)

	fsys.WriteErr[prefPath()] = boom
	err = s.SavePreference("nord")
	require.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), "save")
}

func TestLoadCustom(t *testing.T) {
	t.Parallel()
	fsys := NewMemFS()
	s := testStore(fsys)

	defs, problems, err := s.LoadCustom()
	require.NoError(t, err)
	assert.Empty(t, defs)
	assert.Empty(t, problems, "a missing folder is not a problem")

	fsys.Files[themePath("zeta.json")] = goodFile("zeta")
	fsys.Files[themePath("alpha.JSON")] = goodFile("alpha")
	fsys.Files[themePath("notes.txt")] = []byte("ignored")
	fsys.Files[themePath("broken.json")] = []byte("{")
	fsys.Files[themePath("clash.json")] = goodFile("alpha") // same name as alpha.JSON, later in order
	fsys.Files[themePath("huge.json")] = []byte(strings.Repeat(" ", maxThemeFile+1))
	fsys.Files[themePath("limit.json")] = []byte(strings.Repeat(" ", maxThemeFile)) // exactly the cap: read, then not valid JSON
	fsys.Files[themePath("unreadable.json")] = goodFile("unreadable")
	boom := errors.New("denied")
	fsys.ReadErr[themePath("unreadable.json")] = boom

	defs, problems, err = s.LoadCustom()
	require.NoError(t, err)
	require.Len(t, defs, 2)
	assert.Equal(t, "alpha", defs[0].Name, "files load in name order")
	assert.Equal(t, "zeta", defs[1].Name)
	assert.Equal(t, themePath("alpha.JSON"), defs[0].Path)
	assert.True(t, defs[0].Custom)

	byFile := map[string]string{}
	for _, p := range problems {
		byFile[filepath.Base(p.Path)] = p.Err.Error()
		assert.Contains(t, p.Error(), p.Path)
	}
	assert.Len(t, problems, 5)
	assert.NotContains(t, byFile["limit.json"], "larger than", "a file of exactly the cap is still read")
	assert.Contains(t, byFile["limit.json"], "not valid JSON")
	assert.Contains(t, byFile["broken.json"], "not valid JSON")
	assert.Contains(t, byFile["clash.json"], `"alpha" is already used by alpha.JSON`)
	assert.Contains(t, byFile["huge.json"], "larger than")
	assert.Contains(t, byFile["unreadable.json"], "denied")
}

func TestLoadCustomFolderUnreadable(t *testing.T) {
	t.Parallel()
	fsys := NewMemFS()
	dir := filepath.Join(cfgRoot, "goanime", "themes")
	boom := errors.New("permission denied")
	fsys.ReadDirErr[dir] = boom
	_, _, err := testStore(fsys).LoadCustom()
	require.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), dir)
}

func TestCreate(t *testing.T) {
	t.Parallel()
	fsys := NewMemFS()
	s := testStore(fsys)

	path, err := s.Create("mine", goodFile("mine"))
	require.NoError(t, err)
	assert.Equal(t, themePath("mine.json"), path)
	assert.Contains(t, string(fsys.Files[path]), `"name": "mine"`)

	_, err = s.Create("mine", []byte("other"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
	assert.Contains(t, string(fsys.Files[path]), `"name": "mine"`, "an existing file is never replaced")

	_, err = s.Create("nord", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "built-in")
	_, err = s.Create("Bad Name", nil)
	assert.Error(t, err)

	boom := errors.New("disk full")
	fsys.WriteErr[themePath("full.json")] = boom
	_, err = s.Create("full", nil)
	assert.ErrorIs(t, err, boom)
}

// The real file system: a theme created on disk is read back, and a second
// create leaves it alone.
func TestOSFSOnADisk(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := Store{FS: osFS{}, ConfigDir: func() (string, error) { return root, nil }}

	require.NoError(t, s.SavePreference("dracula"))
	name, err := s.LoadPreference()
	require.NoError(t, err)
	assert.Equal(t, "dracula", name)
	require.NoError(t, s.SavePreference("nord"), "saving again replaces the file")
	name, _ = s.LoadPreference()
	assert.Equal(t, "nord", name)

	path, err := s.Create("mine", goodFile("mine"))
	require.NoError(t, err)
	_, err = s.Create("mine", goodFile("mine"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")

	defs, problems, err := s.LoadCustom()
	require.NoError(t, err)
	assert.Empty(t, problems)
	require.Len(t, defs, 1)
	assert.Equal(t, path, defs[0].Path)

	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temporary file is left behind")

	// A rename that cannot happen (the target is a folder with something in
	// it) fails and leaves no temporary file behind.
	blocked := filepath.Join(root, "blocked.json")
	require.NoError(t, os.MkdirAll(filepath.Join(blocked, "inside"), 0o750))
	require.Error(t, osFS{}.WriteFile(blocked, []byte("x"), false))
	left, err := os.ReadDir(root)
	require.NoError(t, err)
	for _, e := range left {
		assert.False(t, strings.HasPrefix(e.Name(), ".theme-"), "temporary file left: "+e.Name())
	}

	_, err = osFS{}.ReadFile(filepath.Join(root, "missing"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
	assert.Error(t, osFS{}.WriteFile(filepath.Join(path, "child"), nil, false), "a file cannot hold a folder")
	assert.Error(t, osFS{}.WriteFile(filepath.Join(path, "child"), nil, true))
}

func TestDefaultStoreUsesTheUserConfigDir(t *testing.T) {
	t.Parallel()
	s := DefaultStore()
	assert.NotNil(t, s.FS)
	assert.NotNil(t, s.ConfigDir)
}

// ---- metatest: LoadCustom ---------------------------------------------------

// loadViolations is the contract of a store's LoadCustom, run on a folder with
// a fixed set of files.
func loadViolations(load func(Store) ([]Def, []Problem, error)) []string {
	fsys := NewMemFS()
	fsys.Files[themePath("b.json")] = goodFile("b")
	fsys.Files[themePath("a.json")] = goodFile("a")
	fsys.Files[themePath("bad.json")] = []byte("{")
	fsys.Files[themePath("readme.txt")] = []byte("x")
	defs, problems, err := load(testStore(fsys))
	var out []string
	if err != nil {
		return []string{"error: " + err.Error()}
	}
	if len(defs) != 2 {
		return append(out, "wrong number of themes")
	}
	if defs[0].Name != "a" || defs[1].Name != "b" {
		out = append(out, "not in name order")
	}
	if len(problems) != 1 || filepath.Base(problems[0].Path) != "bad.json" {
		out = append(out, "problem not reported")
	}
	if !defs[0].Custom || defs[0].Path != themePath("a.json") {
		out = append(out, "custom or path not set")
	}
	return out
}

func TestLoadCustomMeta(t *testing.T) {
	t.Parallel()
	assert.Empty(t, loadViolations(Store.LoadCustom))

	mutants := map[string]func(Store) ([]Def, []Problem, error){
		"stops at the first bad file": func(s Store) ([]Def, []Problem, error) {
			defs, problems, err := s.LoadCustom()
			if len(problems) > 0 {
				return nil, problems, err
			}
			return defs, problems, err
		},
		"drops problems": func(s Store) ([]Def, []Problem, error) {
			defs, _, err := s.LoadCustom()
			return defs, nil, err
		},
		"reverse order": func(s Store) ([]Def, []Problem, error) {
			defs, problems, err := s.LoadCustom()
			for i, j := 0, len(defs)-1; i < j; i, j = i+1, j-1 {
				defs[i], defs[j] = defs[j], defs[i]
			}
			return defs, problems, err
		},
		"no path": func(s Store) ([]Def, []Problem, error) {
			defs, problems, err := s.LoadCustom()
			for i := range defs {
				defs[i].Path = ""
			}
			return defs, problems, err
		},
		"not custom": func(s Store) ([]Def, []Problem, error) {
			defs, problems, err := s.LoadCustom()
			for i := range defs {
				defs[i].Custom = false
			}
			return defs, problems, err
		},
		"loads the text file too": func(s Store) ([]Def, []Problem, error) {
			defs, problems, err := s.LoadCustom()
			return append(defs, Def{Name: "readme"}), problems, err
		},
	}
	for name, fn := range mutants {
		assert.NotEmpty(t, loadViolations(fn), "mutant not caught: "+name)
	}
}
