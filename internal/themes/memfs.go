package themes

import (
	"io/fs"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// MemFS is an in-memory FS. Tests in this and other packages use it as the
// store's file system, with errors injected where a test needs a failure.
type MemFS struct {
	mu    sync.Mutex
	Files map[string][]byte

	// ReadErr, ReadDirErr and WriteErr, when set for a path, make that call fail.
	ReadErr    map[string]error
	ReadDirErr map[string]error
	WriteErr   map[string]error

	// Writes counts calls to WriteFile, successful or not, in order.
	Writes []string
}

// NewMemFS returns an empty MemFS.
func NewMemFS() *MemFS {
	return &MemFS{Files: map[string][]byte{}, ReadErr: map[string]error{}, ReadDirErr: map[string]error{}, WriteErr: map[string]error{}}
}

// ReadFile returns a file or fs.ErrNotExist.
func (m *MemFS) ReadFile(path string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ReadErr[path]; err != nil {
		return nil, err
	}
	data, ok := m.Files[path]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	return append([]byte(nil), data...), nil
}

// ReadDir lists the files directly inside path, sorted. A folder with no
// files is missing.
func (m *MemFS) ReadDir(path string) ([]fs.DirEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ReadDirErr[path]; err != nil {
		return nil, err
	}
	var names []string
	for p := range m.Files {
		if filepath.Dir(p) == path {
			names = append(names, filepath.Base(p))
		}
	}
	if len(names) == 0 {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	sort.Strings(names)
	entries := make([]fs.DirEntry, len(names))
	for i, n := range names {
		entries[i] = memEntry(n)
	}
	return entries, nil
}

// WriteFile stores data, failing with fs.ErrExist for an exclusive write over
// an existing file.
func (m *MemFS) WriteFile(path string, data []byte, exclusive bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Writes = append(m.Writes, path)
	if err := m.WriteErr[path]; err != nil {
		return err
	}
	if _, ok := m.Files[path]; ok && exclusive {
		return &fs.PathError{Op: "open", Path: path, Err: fs.ErrExist}
	}
	m.Files[path] = append([]byte(nil), data...)
	return nil
}

type memEntry string

func (e memEntry) Name() string               { return string(e) }
func (memEntry) IsDir() bool                  { return false }
func (memEntry) Type() fs.FileMode            { return 0 }
func (e memEntry) Info() (fs.FileInfo, error) { return memInfo(e), nil }

type memInfo string

func (i memInfo) Name() string     { return string(i) }
func (memInfo) Size() int64        { return 0 }
func (memInfo) Mode() fs.FileMode  { return 0 }
func (memInfo) ModTime() time.Time { return time.Time{} }
func (memInfo) IsDir() bool        { return false }
func (memInfo) Sys() any           { return nil }
