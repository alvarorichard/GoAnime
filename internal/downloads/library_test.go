package downloads

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func isolated(t *testing.T) *Library {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, home)
	}
	l, err := Open("")
	require.NoError(t, err)
	return l
}

func TestSavedAndTemporaryDestinations(t *testing.T) {
	l := isolated(t)
	require.Equal(t, l.Standard, l.Destination())
	require.NoError(t, l.Save("~/Meus vídeos/Anime"))
	custom := filepath.Join(l.Home, "Meus vídeos", "Anime")
	assert.DirExists(t, custom)
	override, err := Open("~/Other")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(l.Home, "Other"), override.Destination())
	assert.Equal(t, custom, override.Saved)
	assert.Equal(t, []string{l.Standard, custom, override.Override}, override.Roots())
	again, err := Open("")
	require.NoError(t, err)
	assert.Equal(t, custom, again.Destination())
	require.NoError(t, again.Save(""))
	reset, err := Open("")
	require.NoError(t, err)
	assert.Equal(t, l.Standard, reset.Destination())
	assert.DirExists(t, custom)
}

func TestSaveRejectsFilesAndEscapes(t *testing.T) {
	l := isolated(t)
	require.NoError(t, l.Save("~/First"))
	first := l.Saved
	file := filepath.Join(first, "episode.mp4")
	require.NoError(t, os.WriteFile(file, []byte("data"), 0o600))
	for _, path := range []string{file, "~/../escape", l.Home + "-other", "~/bad\nname", "   "} {
		// os.Root also rejects parent traversal during creation. Resolve
		// must reject it earlier, before the TUI can offer to save it.
		_, err := l.Resolve(path)
		assert.Error(t, err, path)
		assert.Error(t, l.Save(path), path)
		assert.Equal(t, first, l.Saved)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(l.Home, "link")); err == nil {
		assert.Error(t, l.Save("~/link/videos"))
	}
}

func TestScanOverlappingFolders(t *testing.T) {
	l := isolated(t)
	dir := filepath.Join(l.Standard, "anime", "Show", "Season 01")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	for _, file := range []string{"ep 1.MP4", "ep 2.mkv", "ep 3.mp4.part", "sub.srt", ".hidden.mp4"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte("data"), 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "empty.mp4"), nil, 0o600))
	_ = os.Symlink(filepath.Join(dir, "ep 1.MP4"), filepath.Join(dir, "link.mp4"))
	files, err := Scan([]string{l.Standard, dir, filepath.Join(l.Home, "missing")})
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.ElementsMatch(t, []string{"ep 1.MP4", "ep 2.mkv"}, []string{filepath.Base(files[0].Path), filepath.Base(files[1].Path)})
	assert.Equal(t, int64(4), files[0].Size)
}
