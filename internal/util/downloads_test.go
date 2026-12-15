package util

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/downloads"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLibraryRequests(t *testing.T) {
	snapshotGlobalRequest(t)
	snapshotOsArgs(t)
	prev := GlobalLibraryRequest
	t.Cleanup(func() { GlobalLibraryRequest = prev })
	for _, tc := range []struct {
		args []string
		want LibraryRequest
	}{
		{[]string{"--downloads"}, LibraryRequest{Browse: true}},
		{[]string{"--list-downloads"}, LibraryRequest{List: true}},
		{[]string{"--set-download-dir", "~/Anime"}, LibraryRequest{Set: "~/Anime"}},
		{[]string{"--reset-download-dir"}, LibraryRequest{Reset: true}},
	} {
		os.Args = append([]string{"goanime"}, tc.args...)
		_, err := FlagParser()
		require.ErrorIs(t, err, ErrLibraryRequested)
		assert.Equal(t, tc.want, GlobalLibraryRequest)
	}
	for _, args := range [][]string{
		{"--downloads", "--list-downloads"}, {"--set-download-dir="}, {"--reset-download-dir", "-o", "~/Other"}, {"--downloads", "-d", "show", "1"},
	} {
		os.Args = append([]string{"goanime"}, args...)
		_, err := FlagParser()
		assert.Error(t, err)
		assert.NotErrorIs(t, err, ErrLibraryRequested)
	}
	os.Args = []string{"goanime", "-d", "--download-dir", "~/Other", "naruto", "5"}
	_, err := FlagParser()
	require.ErrorIs(t, err, ErrDownloadRequested)
	assert.Equal(t, "~/Other", GlobalDownloadRequest.OutputDir)
}

func TestLibraryPreferencePriority(t *testing.T) {
	old, output, status := DownloadLibrary, GlobalOutputDir, savedLocationStatus
	t.Cleanup(func() { DownloadLibrary, GlobalOutputDir, savedLocationStatus = old, output, status })
	DownloadLibrary = &downloads.Library{Saved: "saved"}
	for _, dir := range []string{"saved", "temporary", "saved"} {
		GlobalOutputDir = ""
		if dir == "temporary" {
			GlobalOutputDir = dir
		}
		assert.Equal(t, dir, DefaultDownloadDir())
		assert.Equal(t, dir, DefaultMovieDownloadDir())
	}
	calls := 0
	savedLocationStatus = func(label, detail string) bool {
		calls++
		assert.Equal(t, "ARCHIVE", label)
		assert.Equal(t, "Episode  02.mp4", detail)
		return true
	}
	PrintSavedLocation("download", "Episode  02.mp4")
	assert.Equal(t, 1, calls)
}

func TestLibraryHelpDocumentsFlags(t *testing.T) {
	old := os.Stdout
	f, err := os.CreateTemp(t.TempDir(), "help")
	require.NoError(t, err)
	os.Stdout = f
	defer func() { os.Stdout = old }()
	ShowBeautifulHelp()
	os.Stdout = old
	require.NoError(t, f.Close())
	out, err := os.ReadFile(f.Name())
	require.NoError(t, err)
	for _, flag := range []string{"--downloads", "--list-downloads", "--set-download-dir", "--reset-download-dir", "--download-dir"} {
		assert.Contains(t, string(out), flag)
	}
}

func TestLibraryDisconnectedVolume(t *testing.T) {
	old := DownloadLibrary
	t.Cleanup(func() { DownloadLibrary = old })
	volume, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	dest := filepath.Join(volume, "shows")
	DownloadLibrary = &downloads.Library{Home: t.TempDir(), Saved: dest}
	require.Error(t, EnsureDownloadDir(filepath.Join(dest, "Series")))
	assert.NoDirExists(t, dest)
	require.NoError(t, os.Mkdir(dest, 0o700))
	require.NoError(t, EnsureDownloadDir(filepath.Join(dest, "Series")))
	assert.DirExists(t, filepath.Join(dest, "Series"))
}
