package handlers

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/downloads"
	"github.com/alvarorichard/Goanime/v2/internal/player"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingLibraryWriter struct{ attempts, limit int }

func (w *failingLibraryWriter) Write(p []byte) (int, error) {
	w.attempts++
	if w.attempts > w.limit {
		return 0, io.ErrClosedPipe
	}
	return len(p), nil
}

func TestLibraryHandlerCascade(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "AppData", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	old, output := util.DownloadLibrary, util.GlobalOutputDir
	tty, browse, scan := libraryInteractive, browseLibrary, scanLibrary
	t.Cleanup(func() {
		util.DownloadLibrary, util.GlobalOutputDir = old, output
		tui.ConfigureDownloads(old, player.LocalVideoCommand)
		libraryInteractive, browseLibrary, scanLibrary = tty, browse, scan
	})
	util.GlobalOutputDir = "~/../escape"
	require.Error(t, ConfigureDownloads())
	assert.Same(t, old, util.DownloadLibrary)
	util.GlobalOutputDir = "~/session"
	dir, err := os.UserConfigDir()
	require.NoError(t, err)
	config := filepath.Join(dir, "goanime", "download-dir.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(config), 0o700))
	require.NoError(t, os.WriteFile(config, []byte("{"), 0o600))
	require.NoError(t, ConfigureDownloads())
	assert.Equal(t, filepath.Join(home, "session"), util.GlobalOutputDir)
	assert.Empty(t, util.DownloadLibrary.Saved)
	require.Error(t, HandleLibraryRequest(util.LibraryRequest{Set: "~/../outside"}, io.Discard))
	call := ""
	libraryInteractive = func() bool { return true }
	browseLibrary = func() error { call += "browse"; return io.EOF }
	scanLibrary = func(roots []string) ([]downloads.Video, error) {
		call += "scan"
		assert.Equal(t, []string{util.DownloadLibrary.Standard, util.GlobalOutputDir}, roots)
		return []downloads.Video{{Path: "bad\n\x1bfile.mp4", Size: 3}, {Path: "next.mkv", Size: 4}}, os.ErrPermission
	}
	r := util.LibraryRequest{Browse: true}
	require.ErrorIs(t, HandleLibraryRequest(r, io.Discard), io.EOF)
	assert.Equal(t, "browse", call)
	libraryInteractive = func() bool { return false }
	var out bytes.Buffer
	require.ErrorIs(t, HandleLibraryRequest(r, &out), os.ErrPermission)
	assert.Equal(t, "browsescan", call)
	assert.Contains(t, out.String(), "bad  file.mp4")
	assert.Contains(t, out.String(), "2 videos, 7 B")
	for _, limit := range []int{0, 1, 2} {
		w := &failingLibraryWriter{limit: limit}
		require.ErrorIs(t, HandleLibraryRequest(r, w), io.ErrClosedPipe)
		assert.Equal(t, limit+1, w.attempts)
	}
}
