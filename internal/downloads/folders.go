package downloads

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Only an explicit selection in the folder browser can grant access outside
// Home. Old string preferences and CLI arguments retain their original scope.
type externalFolder struct {
	Folder string `json:"folder"`
}

var ErrChooseSubfolder = errors.New("choose a subfolder on this drive")

func within(base, dir string) bool {
	rel, err := filepath.Rel(base, dir)
	return err == nil && filepath.IsLocal(rel)
}

// Do not silently redirect a saved destination if a disk disappears or
// someone replaces a directory in the path with a symlink.
func externalDirectory(dir string) (string, error) {
	if !filepath.IsAbs(dir) || filepath.Dir(dir) == dir || strings.IndexFunc(dir, unicode.IsControl) >= 0 {
		return "", ErrChooseSubfolder
	}
	actual, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if actual != dir {
		return "", errors.New("folder path changed")
	}
	info, err := os.Stat(dir) // #nosec G703 -- the folder the user chose for their own downloads
	if err != nil || !info.IsDir() {
		return "", errors.New("folder unavailable")
	}
	return dir, nil
}

// BrowseDir is for navigation only. Resolve aliases in system paths (such as
// /var on macOS) before the user reviews the actual destination.
func (l *Library) BrowseDir(dir string) (string, error) {
	if within(l.Home, dir) {
		return l.Resolve(dir)
	}
	return filepath.EvalSymlinks(dir)
}

// ResolveChild keeps a new directory underneath the folder being viewed.
func (l *Library) ResolveChild(parent, path string) (string, error) {
	if within(l.Home, parent) {
		return l.Resolve(path)
	}
	scope := Library{Home: parent}
	return scope.Resolve(path)
}

// SaveSelection verifies the open folder again before creating its children.
// An empty path is never a reset here; only the reset command calls Save("").
func (l *Library) SaveSelection(parent, path string, create bool) error {
	if !filepath.IsAbs(path) || filepath.Dir(path) == path {
		return ErrChooseSubfolder
	}
	// Only the explicit New Folder action may recreate a missing path.
	if !create {
		if _, err := os.Lstat(path); err != nil {
			return err
		}
	}
	base := l.Home
	if !within(l.Home, parent) {
		actual, err := l.BrowseDir(parent)
		if err != nil || actual != parent {
			return os.ErrNotExist
		}
		base = parent
	}
	return l.saveUnder(base, path, true)
}

// MediaDir permits playback and downloads only within Home or the explicitly
// selected folder, including when it is on another volume.
func (l *Library) MediaDir(dir string) (string, error) {
	if l.Saved != "" && !within(l.Home, l.Saved) && within(l.Saved, dir) {
		base, err := externalDirectory(l.Saved)
		if err != nil {
			return "", err
		}
		scope := Library{Home: base}
		return scope.Resolve(dir)
	}
	return l.Resolve(dir)
}

// A readable folder may be read-only. Probe only on explicit confirmation.
func probeFolder(dir string) error {
	f, err := os.CreateTemp(dir, ".goanime-write-*")
	if err != nil {
		return err
	}
	return errors.Join(f.Close(), os.Remove(f.Name()))
}
