package downloads

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLibraryOpenFailures(t *testing.T) {
	l := isolated(t)
	fail := func() (string, error) { return "", fs.ErrPermission }
	home, config := userHome, userConfig
	t.Cleanup(func() { userHome, userConfig = home, config })
	userHome = fail
	_, err := Open("")
	require.ErrorIs(t, err, fs.ErrPermission)
	userHome, userConfig = home, fail
	_, err = Open("")
	require.ErrorIs(t, err, fs.ErrPermission)
	userConfig = config
	got, err := Open("~/../escape")
	require.Error(t, err)
	require.Nil(t, got)
	require.NoError(t, os.MkdirAll(l.config, 0o700))
	got, err = Open("")
	require.Error(t, err)
	require.Equal(t, l.Standard, got.Destination())
	require.NoError(t, os.Remove(l.config))
	require.NoError(t, os.WriteFile(l.config, []byte("{"), 0o600))
	got, err = Open("~/session")
	require.Error(t, err)
	assert.Empty(t, got.Saved)
	assert.Equal(t, filepath.Join(l.Home, "session"), got.Destination())
}

func TestLibraryPersistenceCascade(t *testing.T) {
	for _, stage := range []string{"abs", "stat", "root", "mkdir", "parent", "create", "write", "rename"} {
		t.Run(stage, func(t *testing.T) {
			l := isolated(t)
			require.NoError(t, l.Save("~/Original"))
			want := l.Saved
			oldPath, oldStat, oldCreate := absolutePath, statPath, createPreference
			restore := func() { absolutePath, statPath, createPreference = oldPath, oldStat, oldCreate }
			t.Cleanup(restore)
			creates := 0
			createPreference = func(dir, pattern string) (*os.File, error) {
				creates++
				if stage == "create" {
					return nil, fs.ErrPermission
				}
				f, err := oldCreate(dir, pattern)
				if err == nil && stage == "write" {
					require.NoError(t, f.Close())
				}
				return f, err
			}
			switch stage {
			case "abs":
				absolutePath = func(string) (string, error) { return "", fs.ErrPermission }
			case "stat":
				statPath = func(string) (os.FileInfo, error) { return nil, fs.ErrPermission }
			case "root":
				l.Home = filepath.Join(l.Home, "missing")
			case "mkdir":
				// Simulate a file appearing after validation.
				require.NoError(t, os.WriteFile(filepath.Join(l.Home, "New"), []byte("occupied"), 0o600))
				statPath = func(string) (os.FileInfo, error) { return nil, fs.ErrNotExist }
			case "parent":
				l.config = filepath.Join(l.config, "nested")
			case "rename":
				l.config = filepath.Dir(l.config)
			}
			require.Error(t, l.Save("~/New"))
			assert.Equal(t, want, l.Saved)
			if stage == "create" || stage == "write" || stage == "rename" {
				assert.Equal(t, 1, creates)
			} else {
				assert.Zero(t, creates)
			}
			restore()
			again, err := Open("")
			require.NoError(t, err)
			assert.Equal(t, want, again.Destination())
			for _, dir := range []string{filepath.Dir(again.config), filepath.Dir(filepath.Dir(again.config))} {
				left, err := filepath.Glob(filepath.Join(dir, ".download-dir-*"))
				require.NoError(t, err)
				assert.Empty(t, left)
			}
		})
	}
}

type missingVideo struct{ fs.DirEntry }

func (missingVideo) Info() (fs.FileInfo, error) { return nil, fs.ErrPermission }

func TestLibraryScanCascade(t *testing.T) {
	l := isolated(t)
	hidden := filepath.Join(l.Standard, ".private")
	require.NoError(t, os.MkdirAll(hidden, 0o700))
	for i, path := range []string{"older.mkv", "a.mp4", "z.mp4", ".private/hidden.mp4"} {
		full := filepath.Join(l.Standard, path)
		require.NoError(t, os.WriteFile(full, []byte("file"), 0o600))
		at := time.Unix(int64(1000+min(i, 1)), 0)
		require.NoError(t, os.Chtimes(full, at, at))
	}
	files, err := Scan([]string{l.Standard, l.Standard})
	require.NoError(t, err)
	require.Len(t, files, 3)
	for i, base := range []string{"a.mp4", "z.mp4", "older.mkv"} {
		assert.Equal(t, base, filepath.Base(files[i].Path))
	}
	for _, stage := range []string{"walk", "entry", "info"} {
		t.Run(stage, func(t *testing.T) {
			files, err := scan([]string{"bad", l.Standard}, func(path string, visit fs.WalkDirFunc) error {
				if path == l.Standard {
					return filepath.WalkDir(path, visit)
				}
				switch stage {
				case "walk":
					return fs.ErrPermission
				case "entry":
					return visit(path, nil, fs.ErrPermission)
				default:
					info, err := os.Stat(filepath.Join(l.Standard, "a.mp4"))
					require.NoError(t, err)
					return visit("a.mp4", missingVideo{fs.FileInfoToDirEntry(info)}, nil)
				}
			})
			require.True(t, errors.Is(err, fs.ErrPermission))
			assert.Len(t, files, 3)
		})
	}
}
