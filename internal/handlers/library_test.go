package handlers

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/downloads"
	"github.com/alvarorichard/Goanime/v2/internal/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLibraryRequestRoutesBothMediaTypes(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, home)
	}
	prev, out := util.DownloadLibrary, util.GlobalOutputDir
	t.Cleanup(func() { util.DownloadLibrary, util.GlobalOutputDir = prev, out })
	l, err := downloads.Open("")
	require.NoError(t, err)
	util.DownloadLibrary, util.GlobalOutputDir = l, ""
	var buf bytes.Buffer
	require.NoError(t, HandleLibraryRequest(util.LibraryRequest{Set: "~/Media"}, &buf))
	dir := filepath.Join(home, "Media")
	assert.Equal(t, dir, util.DefaultDownloadDir())
	assert.Equal(t, dir, util.DefaultMovieDownloadDir())
	util.GlobalOutputDir = filepath.Join(home, "Season")
	assert.Equal(t, util.GlobalOutputDir, util.DefaultMovieDownloadDir())
	util.GlobalOutputDir = ""
	file := filepath.Join(dir, "movie.mp4")
	require.NoError(t, os.WriteFile(file, []byte("abc"), 0o600))
	require.NoError(t, HandleLibraryRequest(util.LibraryRequest{List: true}, &buf))
	assert.Contains(t, buf.String(), file)
	assert.Contains(t, buf.String(), "3 B")
	require.NoError(t, HandleLibraryRequest(util.LibraryRequest{Reset: true}, &buf))
	assert.Equal(t, filepath.Join(l.Standard, "anime"), util.DefaultDownloadDir())
	assert.Equal(t, filepath.Join(l.Standard, "movies"), util.DefaultMovieDownloadDir())
	assert.FileExists(t, file)
}

func TestSavingAFolderSaysTheVariableWins(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, home)
	}
	t.Setenv(downloads.EnvDir, "~/Env")
	prev, out := util.DownloadLibrary, util.GlobalOutputDir
	t.Cleanup(func() { util.DownloadLibrary, util.GlobalOutputDir = prev, out })
	util.GlobalOutputDir = ""
	require.NoError(t, ConfigureDownloads())

	var buf bytes.Buffer
	require.NoError(t, HandleLibraryRequest(util.LibraryRequest{Set: "~/Media"}, &buf))
	env := filepath.Join(home, "Env")
	assert.Contains(t, buf.String(), downloads.EnvDir)
	assert.Contains(t, buf.String(), env)
	assert.Equal(t, env, util.DefaultDownloadDir())
	assert.Equal(t, env, util.DefaultMovieDownloadDir())
}
