package player

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/alvarorichard/Goanime/v2/internal/downloads"
	"github.com/alvarorichard/Goanime/v2/internal/util"
	"github.com/alvarorichard/Goanime/v2/internal/util/leakcheck"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalVideoCommandBoundary(t *testing.T) {
	old := localPlayerPaths
	t.Cleanup(func() { localPlayerPaths = old })
	localPlayerPaths = func() ([]string, error) { return nil, os.ErrNotExist }
	cmd, err := LocalVideoCommand("video.mp4")
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.Nil(t, cmd)
	bin := filepath.Join(t.TempDir(), "mpv")
	localPlayerPaths = func() ([]string, error) { return []string{bin, "other"}, nil }
	file := filepath.Join(t.TempDir(), "--episode 1.mkv")
	cmd, err = LocalVideoCommand(file)
	require.NoError(t, err)
	assert.Equal(t, []string{bin, "--", file}, cmd.Args)
	assert.Nil(t, cmd.Process)
}

func TestLibraryTransferCascade(t *testing.T) {
	baseline := leakcheck.Count(t)
	t.Cleanup(func() { leakcheck.AssertNoNewLeaks(t, baseline) })
	dir, resolveErr := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, resolveErr)
	lib, output, subtitles := util.DownloadLibrary, util.GlobalOutputDir, util.GetGlobalSubtitles()
	oldTTY, oldInput, oldProgress := downloadTerminal, stdinIsTerminal, downloadProgress
	oldStream, oldBlogger := streamDownloaders, bloggerTransfer
	prev := GetBloggerVideoURL()
	media := snapshotMedia()
	oldOut := os.Stdout
	t.Cleanup(func() {
		os.Stdout = oldOut
		util.DownloadLibrary, util.GlobalOutputDir = lib, output
		util.SetGlobalSubtitles(subtitles)
		downloadTerminal, stdinIsTerminal, downloadProgress = oldTTY, oldInput, oldProgress
		streamDownloaders, bloggerTransfer = oldStream, oldBlogger
		bloggerProxy.mu.Lock()
		bloggerProxy.videoURL = prev
		bloggerProxy.mu.Unlock()
		SetAnimeName(media.AnimeName, media.AnimeSeason)
		SetMediaType(media.IsMovieOrTV)
	})
	util.DownloadLibrary = &downloads.Library{Home: t.TempDir(), Saved: dir}
	util.GlobalOutputDir = ""
	util.SetGlobalSubtitles(nil)
	SetAnimeName("", 0)
	SetMediaType(false)
	path, err := createEpisodePath("https://example.test/video/show", 3)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "show"), filepath.Dir(path))
	downloadTerminal = func() bool { return true }
	stdinIsTerminal = func() bool { return false }
	downloadProgress = func(m tea.Model, _ ...tea.ProgramOption) *tea.Program {
		return tea.NewProgram(m, tea.WithInput(nil), tea.WithoutRenderer(), tea.WithoutSignalHandler())
	}
	bloggerProxy.mu.Lock()
	bloggerProxy.videoURL = "https://example.test/video"
	bloggerProxy.mu.Unlock()
	transfer := func(_ string, path string, _ *model) error {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			return err
		}
		return os.Truncate(path, max(minDownloadedVideoSize, minBloggerEpisodeSize))
	}
	streamDownloaders = streamEngines{nativeHLS: transfer}
	bloggerTransfer = func(u, p string, _ int, m *model) error { return transfer(u, p, m) }
	for i, url := range []string{"https://example.test/video.m3u8", "http://127.0.0.1/blogger_proxy"} {
		out, err := os.CreateTemp(dir, "log")
		require.NoError(t, err)
		os.Stdout = out
		ep := []string{"1", "2"}[i]
		err = downloadAndPlayEpisode(url, nil, i+1, "https://example.test/show", ep, 0, 0, nil)
		os.Stdout = oldOut
		require.ErrorIs(t, err, ErrUserQuit)
		_, err = out.Seek(0, io.SeekStart)
		require.NoError(t, err)
		log, err := io.ReadAll(out)
		require.NoError(t, err)
		require.NoError(t, out.Close())
		assert.Contains(t, string(log), "Download of episode "+ep+" completed!")
		assert.Contains(t, string(log), dir)
	}
	files, err := downloads.Scan([]string{dir})
	require.NoError(t, err)
	assert.Len(t, files, 2)
}

func TestLibrarySelectedDriveBoundary(t *testing.T) {
	old := util.DownloadLibrary
	t.Cleanup(func() { util.DownloadLibrary = old })
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	volume, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	file := filepath.Join(volume, "Series", "01.mp4")
	util.DownloadLibrary = nil
	_, err = sanitizeOutputPath(filepath.Join(home, "local.mp4"))
	require.NoError(t, err)
	_, err = sanitizeOutputPath(filepath.Join(home+"-other", "local.mp4"))
	require.Error(t, err)
	util.DownloadLibrary = &downloads.Library{Home: home, Saved: volume}
	got, err := sanitizeOutputPath(file)
	require.NoError(t, err)
	assert.Equal(t, file, got)
	_, err = sanitizeOutputPath(filepath.Join(volume+"-other", "local.mp4"))
	require.Error(t, err)
	util.DownloadLibrary.Saved = ""
	_, err = sanitizeOutputPath(file)
	require.Error(t, err)
}
