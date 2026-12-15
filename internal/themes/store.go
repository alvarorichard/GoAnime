package themes

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/alvarorichard/Goanime/v2/internal/util/jsonx"
)

const (
	// preferenceFile holds the theme the user picked, inside the goanime config
	// folder.
	preferenceFile    = "theme.json"
	preferenceVersion = 1
	// themesFolder holds the user's own theme files.
	themesFolder = "themes"
	// themeExt is the extension of a theme file.
	themeExt = ".json"
	// maxThemeFile caps what is read from a theme file, so a wrong file in the
	// folder cannot fill memory.
	maxThemeFile = 64 << 10
)

// FS is the part of the file system the store touches. Tests replace it with
// an in-memory fake.
type FS interface {
	ReadFile(path string) ([]byte, error)
	ReadDir(path string) ([]fs.DirEntry, error)
	// WriteFile writes data so that a crash never leaves half a file, creating
	// the folder when missing. With exclusive set it fails with fs.ErrExist
	// when the file is already there.
	WriteFile(path string, data []byte, exclusive bool) error
}

// Store reads and writes the user's theme choice and theme files.
type Store struct {
	FS        FS
	ConfigDir func() (string, error)
}

// DefaultStore uses the real file system and the user config folder.
func DefaultStore() Store {
	return Store{FS: osFS{}, ConfigDir: os.UserConfigDir}
}

func (s Store) root() (string, error) {
	if s.ConfigDir == nil {
		return "", errors.New("themes: no config folder")
	}
	dir, err := s.ConfigDir()
	if err != nil {
		return "", fmt.Errorf("themes: no config folder: %w", err)
	}
	return filepath.Join(dir, "goanime"), nil
}

// Dir is the folder of the user's theme files: <user config dir>/goanime/themes.
func (s Store) Dir() (string, error) {
	root, err := s.root()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, themesFolder), nil
}

// PreferencePath is where the chosen theme is saved.
func (s Store) PreferencePath() (string, error) {
	root, err := s.root()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, preferenceFile), nil
}

type preferenceDoc struct {
	Version int    `json:"version"`
	Theme   string `json:"theme"`
}

// LoadPreference returns the saved theme name. A missing file is not an error:
// it returns "" and nothing was chosen yet.
func (s Store) LoadPreference() (string, error) {
	path, err := s.PreferencePath()
	if err != nil {
		return "", err
	}
	data, err := s.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("theme preference: read %s: %w", path, err)
	}
	var doc preferenceDoc
	if err := jsonx.Unmarshal(data, &doc); err != nil {
		return "", fmt.Errorf("theme preference: %s is not valid: %w", path, err)
	}
	if doc.Version > preferenceVersion {
		return "", fmt.Errorf("theme preference: %s is version %d, this GoAnime reads up to %d", path, doc.Version, preferenceVersion)
	}
	return CanonicalName(doc.Theme), nil
}

// SavePreference remembers the theme for the next launch.
func (s Store) SavePreference(name string) error {
	path, err := s.PreferencePath()
	if err != nil {
		return err
	}
	data, err := jsonx.Marshal(preferenceDoc{Version: preferenceVersion, Theme: name})
	if err != nil {
		return fmt.Errorf("theme preference: encode: %w", err)
	}
	if err := s.FS.WriteFile(path, append(data, '\n'), false); err != nil {
		return fmt.Errorf("theme preference: save %s: %w", path, err)
	}
	return nil
}

// Problem is a theme file that could not be used, and why.
type Problem struct {
	Path string
	Err  error
}

func (p Problem) Error() string { return p.Path + ": " + p.Err.Error() }

// LoadCustom reads every theme file in the themes folder. Files that cannot be
// used come back as problems and never stop the others. Two files claiming one
// name keep the first in file order. A missing folder is not an error.
func (s Store) LoadCustom() (defs []Def, problems []Problem, err error) {
	dir, err := s.Dir()
	if err != nil {
		return nil, nil, err
	}
	entries, err := s.FS.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("themes: read %s: %w", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), themeExt) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	seen := map[string]string{}
	for _, file := range names {
		path := filepath.Join(dir, file)
		data, rerr := s.FS.ReadFile(path)
		if rerr != nil {
			problems = append(problems, Problem{Path: path, Err: rerr})
			continue
		}
		if len(data) > maxThemeFile {
			problems = append(problems, Problem{Path: path, Err: fmt.Errorf("file is larger than %d bytes", maxThemeFile)})
			continue
		}
		def, perr := ParseFile(data, strings.TrimSuffix(file, filepath.Ext(file)))
		if perr != nil {
			problems = append(problems, Problem{Path: path, Err: perr})
			continue
		}
		if first, dup := seen[def.Name]; dup {
			problems = append(problems, Problem{Path: path, Err: fmt.Errorf("theme name %q is already used by %s", def.Name, filepath.Base(first))})
			continue
		}
		seen[def.Name] = path
		def.Path = path
		defs = append(defs, def)
	}
	return defs, problems, nil
}

// FilePath is where a theme named name is kept.
func (s Store) FilePath(name string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	dir, err := s.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name+themeExt), nil
}

// Create writes a new theme file and returns its path. It never replaces a
// file that is already there.
func (s Store) Create(name string, data []byte) (string, error) {
	if IsBuiltin(name) {
		return "", fmt.Errorf("theme name %q is taken by a built-in theme", name)
	}
	path, err := s.FilePath(name)
	if err != nil {
		return "", err
	}
	if err := s.FS.WriteFile(path, data, true); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("%s already exists; pick another name or edit that file", path)
		}
		return "", fmt.Errorf("themes: write %s: %w", path, err)
	}
	return path, nil
}

// osFS is the real file system.
type osFS struct{}

func (osFS) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path) // #nosec G304 -- the user's own config files
}

func (osFS) ReadDir(path string) ([]fs.DirEntry, error) { return os.ReadDir(path) }

func (osFS) WriteFile(path string, data []byte, exclusive bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if exclusive {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- the user's own config folder
		if err != nil {
			return err
		}
		_, werr := f.Write(data)
		cerr := f.Close()
		if err := errors.Join(werr, cerr); err != nil {
			_ = os.Remove(path)
			return err
		}
		return nil
	}
	tmp, err := os.CreateTemp(dir, ".theme-*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}
