// Package downloads owns the local video library and the destination shared
// by the command line and the interactive download screens.
package downloads

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Library is configured once at startup. Only the UI changes the saved path.
// Scans get a snapshot of the roots before leaving the UI thread.
type Library struct {
	Home, Standard, Override, Saved string
	// Env is the folder GOANIME_DOWNLOAD_DIR names. It wins over Saved, and
	// Override (-o) wins over it.
	Env    string
	config string
}

// EnvDir is the variable that names the default download folder.
const EnvDir = "GOANIME_DOWNLOAD_DIR"

// Keep the fallible OS operations together. A disk failure must leave the
// last committed preference usable both in memory and on disk.
var (
	userHome         = os.UserHomeDir
	userConfig       = os.UserConfigDir
	absolutePath     = filepath.Abs
	statPath         = os.Lstat
	createPreference = os.CreateTemp
	checkFolderWrite = probeFolder
)

func Open(override string) (*Library, error) {
	home, err := userHome()
	if err != nil {
		return nil, err
	}
	dir, err := userConfig()
	if err != nil {
		return nil, err
	}
	l := &Library{Home: home, Standard: filepath.Join(home, ".local", "goanime", "downloads"), config: filepath.Join(dir, "goanime", "download-dir.json")}
	if override != "" {
		l.Override, err = l.Resolve(override)
		if err != nil {
			return nil, err
		}
	}
	var envErr error
	if env := os.Getenv(EnvDir); env != "" {
		// Under the home folder, like -o: only the folder browser may choose
		// a place outside it.
		if l.Env, envErr = l.Resolve(env); envErr != nil {
			envErr = fmt.Errorf("%s: %w", EnvDir, envErr)
		}
	}
	return l, errors.Join(envErr, l.loadSaved())
}

func (l *Library) loadSaved() error {
	data, err := os.ReadFile(l.config) // #nosec G304 -- fixed file in the user configuration directory
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.HasPrefix(strings.TrimSpace(string(data)), "{") {
		var chosen externalFolder
		if err := json.Unmarshal(data, &chosen); err != nil {
			return err
		}
		l.Saved, err = externalDirectory(chosen.Folder)
		return err
	}
	var path string
	if err := json.Unmarshal(data, &path); err != nil {
		return err
	}
	if path != "" {
		l.Saved, err = l.Resolve(path)
	}
	return err
}

// Resolve checks even the existing prefix of a not-yet-created folder.
// A symlink in that prefix must never redirect downloads outside the home.
func (l *Library) Resolve(path string) (string, error) {
	dir, _, err := l.resolve(path)
	return dir, err
}

// Return the same validated relative path for use with os.Root.
func (l *Library) resolve(path string) (string, string, error) {
	if strings.TrimSpace(path) == "" || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return "", "", errors.New("invalid download directory")
	}
	path = filepath.FromSlash(path)
	if path == "~" || strings.HasPrefix(path, "~"+string(filepath.Separator)) {
		path = filepath.Join(l.Home, path[1:])
	}
	dir, err := absolutePath(path)
	if err != nil {
		return "", "", err
	}
	rel, err := filepath.Rel(l.Home, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return "", "", fmt.Errorf("choose a directory inside %s", l.Home)
	}
	cur := l.Home
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		info, statErr := statPath(cur)
		if errors.Is(statErr, fs.ErrNotExist) {
			break
		}
		if statErr != nil {
			return "", "", statErr
		}
		if !info.IsDir() {
			return "", "", fmt.Errorf("expected a directory, not a file or symlink: %s", cur)
		}
	}
	return dir, rel, nil
}

// Save creates a chosen folder and atomically replaces the preference. An
// empty path restores the separate anime/movies folders. No videos are moved.
func (l *Library) Save(path string) error {
	return l.saveUnder(l.Home, path, false)
}

func (l *Library) saveUnder(base, path string, checkWrite bool) error {
	if path != "" {
		scope := Library{Home: base}
		dir, rel, err := scope.resolve(path)
		if err != nil {
			return err
		}
		root, err := os.OpenRoot(base)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		if err := root.MkdirAll(rel, 0o700); err != nil {
			return err
		}
		if checkWrite {
			if err := checkFolderWrite(dir); err != nil {
				return err
			}
		}
		path = dir
	}
	var preference any = path
	if path != "" && !within(l.Home, path) {
		preference = externalFolder{Folder: path}
	}
	if err := l.persist(preference); err != nil {
		return err
	}
	l.Saved = path
	return nil
}

func (l *Library) persist(path any) error {
	if err := os.MkdirAll(filepath.Dir(l.config), 0o700); err != nil {
		return err
	}
	f, err := createPreference(filepath.Dir(l.config), ".download-dir-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	writeErr := json.NewEncoder(f).Encode(path)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), l.config); err != nil {
		return err
	}
	return nil
}

func (l *Library) Destination() string {
	if l.Override != "" {
		return l.Override
	}
	return l.Default()
}

// Default returns the chosen destination independently of a one-run override.
func (l *Library) Default() string {
	if dir := l.Chosen(); dir != "" {
		return dir
	}
	return l.Standard
}

// Chosen is the default folder the user picked, by GOANIME_DOWNLOAD_DIR or by
// saving one. Empty keeps the separate anime and movie folders.
func (l *Library) Chosen() string {
	if l.Env != "" {
		return l.Env
	}
	return l.Saved
}

// Roots includes existing default downloads even when a new output folder
// is selected. Scan deduplicates overlapping paths.
func (l *Library) Roots() []string {
	roots := []string{l.Standard}
	for _, dir := range []string{l.Env, l.Saved, l.Override} {
		if dir != "" && !slices.Contains(roots, dir) {
			roots = append(roots, dir)
		}
	}
	return roots
}

type Video struct {
	Path     string
	Size     int64
	Modified time.Time
}

func videoFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4", ".mkv", ".webm", ".avi", ".mov", ".m4v", ".mpeg", ".mpg", ".flv", ".m2ts":
		return true
	}
	return false
}

// Scan skips hidden entries, links, subtitles and temporary download files.
// An unreadable subtree does not hide results from other directories.
func Scan(roots []string) ([]Video, error) {
	return scan(roots, filepath.WalkDir)
}

func scan(roots []string, walk func(string, fs.WalkDirFunc) error) ([]Video, error) {
	var videos []Video
	var problem error
	seen := make(map[string]bool)
	for _, root := range roots {
		err := walk(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				if !errors.Is(err, fs.ErrNotExist) && problem == nil {
					problem = err
				}
				return nil
			}
			if path != root && strings.HasPrefix(entry.Name(), ".") {
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 || !videoFile(path) || seen[path] {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				if problem == nil {
					problem = err
				}
				return nil
			}
			if info.Mode().IsRegular() && info.Size() > 0 {
				seen[path] = true
				videos = append(videos, Video{path, info.Size(), info.ModTime()})
			}
			return nil
		})
		if err != nil && problem == nil {
			problem = err
		}
	}
	slices.SortFunc(videos, func(a, b Video) int {
		if c := b.Modified.Compare(a.Modified); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	return videos, problem
}
