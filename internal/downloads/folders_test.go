package downloads

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelectedVolumeCascade(t *testing.T) {
	l := isolated(t)
	external, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	path := filepath.Join(external, "Videos", "Anime")
	require.Error(t, l.Save(path), "CLI input alone cannot grant external access")
	got, err := l.ResolveChild(external, path)
	require.NoError(t, err)
	assert.Equal(t, path, got)
	_, err = l.ResolveChild(external, filepath.Dir(external))
	require.Error(t, err)
	_, err = l.ResolveChild(l.Home, filepath.Join(l.Home, "Shows"))
	require.NoError(t, err)
	require.ErrorIs(t, l.SaveSelection(external, path, false), os.ErrNotExist)
	require.NoError(t, l.SaveSelection(external, path, true))
	assert.DirExists(t, path)
	l, err = Open("")
	require.NoError(t, err)
	assert.Equal(t, path, l.Destination())
	assert.Equal(t, []string{l.Standard, path}, l.Roots())
	local, err := l.BrowseDir(l.Home)
	require.NoError(t, err)
	assert.Equal(t, l.Home, local)
	episodeDir := filepath.Join(path, "Season 01")
	got, err = l.MediaDir(episodeDir)
	require.NoError(t, err)
	assert.Equal(t, episodeDir, got)
	_, err = l.MediaDir(path + "-other")
	assert.Error(t, err)
	require.NoError(t, os.Rename(path, path+"-moved"))
	_, err = l.MediaDir(episodeDir)
	assert.Error(t, err)
	missing, err := Open("")
	require.Error(t, err)
	assert.Empty(t, missing.Saved)
	assert.NoDirExists(t, path)
	require.Error(t, l.SaveSelection(path, episodeDir, true))
}

func TestFolderAccessFailures(t *testing.T) {
	l := isolated(t)
	require.NoError(t, l.Save("~/First"))
	want := l.Saved
	require.ErrorIs(t, l.SaveSelection(l.Home, "", false), ErrChooseSubfolder)
	_, err := externalDirectory(".")
	assert.ErrorIs(t, err, ErrChooseSubfolder)
	external, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	_, err = externalDirectory(external + string(filepath.Separator) + ".")
	assert.Error(t, err)
	file := filepath.Join(external, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	_, err = externalDirectory(file)
	assert.Error(t, err)
	assert.Error(t, probeFolder(file))
	// Existing preference must survive a write probe failure.
	prev := checkFolderWrite
	t.Cleanup(func() { checkFolderWrite = prev })
	checkFolderWrite = func(string) error { return os.ErrPermission }
	require.ErrorIs(t, l.SaveSelection(l.Home, l.Home, false), os.ErrPermission)
	assert.Equal(t, want, l.Saved)
	reopened, err := Open("")
	require.NoError(t, err)
	assert.Equal(t, want, reopened.Saved)
	require.NoError(t, os.WriteFile(l.config, []byte("invalid"), 0o600))
	_, err = Open("")
	assert.Error(t, err)
}
