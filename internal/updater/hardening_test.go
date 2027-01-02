package updater

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withMaxUpdateBytes(t *testing.T, limit int64) {
	t.Helper()
	prev := maxUpdateBytes
	maxUpdateBytes = limit
	t.Cleanup(func() { maxUpdateBytes = prev })
}

func withVerifyUpdateBinary(t *testing.T, fn func(string) error) {
	t.Helper()
	prev := verifyUpdateBinaryFn
	verifyUpdateBinaryFn = fn
	t.Cleanup(func() { verifyUpdateBinaryFn = prev })
}

func TestIsVersionNewer_SemVerPrecedence(t *testing.T) {
	tests := []struct {
		name     string
		latest   string
		current  string
		expected bool
		hasError bool
	}{
		{"stable is newer than rc", "2.0.0", "2.0.0-rc.1", true, false},
		{"rc is not newer than stable", "2.0.0-rc.1", "2.0.0", false, false},
		{"rc.2 newer than rc.1", "2.0.0-rc.2", "2.0.0-rc.1", true, false},
		{"rc.10 newer than rc.2", "2.0.0-rc.10", "2.0.0-rc.2", true, false},
		{"beta newer than alpha", "2.0.0-beta", "2.0.0-alpha", true, false},
		{"numeric identifier before alphanumeric", "2.0.0-alpha", "2.0.0-1", true, false},
		{"longer prerelease is newer", "2.0.0-alpha.1", "2.0.0-alpha", true, false},
		{"build metadata ignored equal", "2.0.0+build.1", "2.0.0+build.2", false, false},
		{"build metadata ignored older", "2.0.0+build.1", "2.0.1+build.2", false, false},
		{"build metadata ignored newer", "2.0.1+meta", "2.0.0+meta", true, false},
		{"pre-release with build metadata", "2.0.0-rc.2+abc", "2.0.0-rc.1+def", true, false},
		{"short version equals padded", "2.0", "2.0.0", false, false},
		{"v prefix with pre-release", "v2.1.0-rc.1", "2.0.9", true, false},
		{"invalid prerelease empty", "2.0.0-", "2.0.0", false, true},
		{"invalid build metadata", "2.0.0+", "2.0.0", false, true},
		{"invalid prerelease character", "2.0.0-rc_1", "2.0.0", false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := isVersionNewer(tt.latest, tt.current)
			if tt.hasError {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestDownloadAsset_RejectsOversizedContentLength(t *testing.T) {
	withMaxUpdateBytes(t, 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	_, err := downloadAssetWithTestFlag(server.URL, "asset", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "too large")
}

func TestDownloadAsset_RejectsOversizedStream(t *testing.T) {
	withMaxUpdateBytes(t, 16)
	tempDir := t.TempDir()
	t.Setenv("TMPDIR", tempDir)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush() // force chunked transfer so Content-Length is unknown
		}
		_, _ = w.Write([]byte(strings.Repeat("A", 128)))
	}))
	t.Cleanup(server.Close)

	_, err := downloadAssetWithTestFlag(server.URL, "asset", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exceeds")

	// The rejected partial file must not be left behind.
	entries, readErr := os.ReadDir(tempDir)
	require.NoError(t, readErr)
	assert.Empty(t, entries)
}

func TestDownloadAsset_RejectsBlockedRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://evil.example.invalid/payload", http.StatusFound)
	}))
	t.Cleanup(server.Close)

	_, err := downloadAssetWithTestFlag(server.URL, "asset", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "redirect")
}

func TestDownloadAsset_ClientTimeout(t *testing.T) {
	prev := downloadRequestTimeout
	downloadRequestTimeout = 50 * time.Millisecond
	t.Cleanup(func() { downloadRequestTimeout = prev })

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		_, _ = w.Write([]byte("late"))
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})

	_, err := downloadAssetWithTestFlag(server.URL, "asset", true)
	require.Error(t, err)
}

func TestDownloadAsset_DoesNotFollowPredictableTempSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation is not reliable without extra privileges on Windows")
	}

	tempDir := t.TempDir()
	t.Setenv("TMPDIR", tempDir)

	victim := filepath.Join(tempDir, "victim")
	require.NoError(t, os.WriteFile(victim, []byte("untouched"), 0o600))
	link := filepath.Join(tempDir, "goanime-update-test-binary")
	require.NoError(t, os.Symlink(victim, link))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("downloaded"))
	}))
	t.Cleanup(server.Close)

	tempFile, err := downloadAssetWithTestFlag(server.URL, "test-binary", true)
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Remove(tempFile) })

	assert.NotEqual(t, link, tempFile)
	content, err := os.ReadFile(tempFile)
	require.NoError(t, err)
	assert.Equal(t, "downloaded", string(content))

	victimContent, err := os.ReadFile(victim)
	require.NoError(t, err)
	assert.Equal(t, "untouched", string(victimContent), "a pre-planted symlink must never be followed")

	if runtime.GOOS != "windows" {
		info, err := os.Stat(tempFile)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestDownloadAsset_RejectsUnsupportedScheme(t *testing.T) {
	_, err := downloadAssetWithTestFlag("file:///etc/passwd", "asset", true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "URL validation")
}

func TestExtractExecutableFromZipAsset_RejectsOversizedEntry(t *testing.T) {
	withMaxUpdateBytes(t, 16)
	tempDir := t.TempDir()
	zipPath := filepath.Join(tempDir, "goanime-windows-amd64.zip")
	createTestZip(t, zipPath, map[string]string{
		"goanime-windows-amd64.exe": strings.Repeat("X", 64),
	})

	_, _, err := extractExecutableFromZipAsset(zipPath)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "too large")
}

func TestExtractExecutableFromZipAsset_AcceptsWithinLimit(t *testing.T) {
	withMaxUpdateBytes(t, 64)
	tempDir := t.TempDir()
	zipPath := filepath.Join(tempDir, "goanime-windows-amd64.zip")
	createTestZip(t, zipPath, map[string]string{
		"goanime-windows-amd64.exe": "portable",
	})

	exePath, cleanup, err := extractExecutableFromZipAsset(zipPath)
	require.NoError(t, err)
	t.Cleanup(cleanup)
	content, err := os.ReadFile(exePath)
	require.NoError(t, err)
	assert.Equal(t, "portable", string(content))
}

func TestVerifyUpdateBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script probe test is Unix-only")
	}

	dir := t.TempDir()

	good := filepath.Join(dir, "good")
	require.NoError(t, os.WriteFile(good, []byte("#!/bin/sh\necho 'GoAnime v9.9.9'\n"), 0o600))
	require.NoError(t, verifyUpdateBinary(good))

	wrongOutput := filepath.Join(dir, "wrong")
	require.NoError(t, os.WriteFile(wrongOutput, []byte("#!/bin/sh\necho 'something else'\n"), 0o600))
	err := verifyUpdateBinary(wrongOutput)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected version")

	broken := filepath.Join(dir, "broken")
	require.NoError(t, os.WriteFile(broken, []byte("#!/bin/sh\nexit 1\n"), 0o600))
	err = verifyUpdateBinary(broken)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--version")
}

func TestPerformUpdate_RejectsConcurrentUpdate(t *testing.T) {
	dir := t.TempDir()
	currentExe := filepath.Join(dir, "current")
	require.NoError(t, os.WriteFile(currentExe, []byte("ORIGINAL"), 0o755))

	lock, err := acquireUpdateLock(currentExe)
	require.NoError(t, err)
	defer lock.release()

	withPerformHooks(t,
		func(*GitHubRelease) (string, string, error) { return "u", "asset", nil },
		func(string, string) (string, error) {
			t.Fatal("download must not start while another update holds the lock")
			return "", nil
		},
		func() (string, error) { return currentExe, nil },
		nil,
	)

	err = PerformUpdate(&GitHubRelease{})
	require.ErrorIs(t, err, ErrUpdateInProgress)
	got, readErr := os.ReadFile(currentExe)
	require.NoError(t, readErr)
	assert.Equal(t, "ORIGINAL", string(got))
}

func TestRollback_RejectsConcurrentUpdate(t *testing.T) {
	dir := t.TempDir()
	currentExe := filepath.Join(dir, "current")
	require.NoError(t, os.WriteFile(currentExe, []byte("CURRENT"), 0o755))
	require.NoError(t, os.WriteFile(updateBackupPath(currentExe), []byte("BACKUP"), 0o755))

	lock, err := acquireUpdateLock(currentExe)
	require.NoError(t, err)
	defer lock.release()

	prevExe := osExecutableFn
	t.Cleanup(func() { osExecutableFn = prevExe })
	osExecutableFn = func() (string, error) { return currentExe, nil }

	err = Rollback()
	require.ErrorIs(t, err, ErrUpdateInProgress)
	got, readErr := os.ReadFile(currentExe)
	require.NoError(t, readErr)
	assert.Equal(t, "CURRENT", string(got))
}

func TestPerformUpdate_VerificationFailureLeavesInstallUntouched(t *testing.T) {
	dir := t.TempDir()
	currentExe := filepath.Join(dir, "current")
	require.NoError(t, os.WriteFile(currentExe, []byte("ORIGINAL"), 0o755))
	src := filepath.Join(dir, "asset")
	require.NoError(t, os.WriteFile(src, []byte("DOWNLOADED"), 0o644))

	withPerformHooks(t,
		func(*GitHubRelease) (string, string, error) { return "u", "asset", nil },
		func(string, string) (string, error) { return src, nil },
		func() (string, error) { return currentExe, nil },
		func(string, string) error {
			t.Fatal("replacement must not run when verification fails")
			return nil
		},
	)
	verifyUpdateBinaryFn = func(string) error { return errors.New("will not start") }

	err := PerformUpdate(&GitHubRelease{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nothing was installed")
	got, readErr := os.ReadFile(currentExe)
	require.NoError(t, readErr)
	assert.Equal(t, "ORIGINAL", string(got))
	assert.NoFileExists(t, updateBackupPath(currentExe))
	assert.NoFileExists(t, updateMarkerPath(currentExe))
}

func TestReplaceExecutableAtomic_MissingSourceLeavesCurrentIntact(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("atomic rename branch is Unix-only")
	}

	dir := t.TempDir()
	currentExe := filepath.Join(dir, "goanime")
	require.NoError(t, os.WriteFile(currentExe, []byte("CURRENT"), 0o755))

	err := replaceExecutableAtomic(currentExe, filepath.Join(dir, "missing"))
	require.Error(t, err)

	content, readErr := os.ReadFile(currentExe)
	require.NoError(t, readErr)
	assert.Equal(t, "CURRENT", string(content))

	entries, readDirErr := os.ReadDir(dir)
	require.NoError(t, readDirErr)
	require.Len(t, entries, 1, "no partial replacement file may be left behind")
	assert.Equal(t, "goanime", entries[0].Name())
}

func TestRollbackExecutable_RestoresBackupAndCleansArtifacts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix atomic rollback branch")
	}

	dir := t.TempDir()
	currentExe := filepath.Join(dir, "goanime")
	require.NoError(t, os.WriteFile(currentExe, []byte("BROKEN-NEW"), 0o755))
	require.NoError(t, os.WriteFile(updateBackupPath(currentExe), []byte("WORKING-OLD"), 0o755))
	require.NoError(t, os.WriteFile(updateStagedPath(currentExe), []byte("staged"), 0o644))
	require.NoError(t, os.WriteFile(updateScriptPath(currentExe), []byte("@echo off"), 0o644))
	require.NoError(t, os.WriteFile(updateMarkerPath(currentExe), []byte(strings.Repeat("a", 64)+"\n"), 0o600))

	withVerifyUpdateBinary(t, func(path string) error {
		assert.Equal(t, updateBackupPath(currentExe), path)
		return nil
	})

	require.NoError(t, rollbackExecutable(currentExe))

	content, err := os.ReadFile(currentExe)
	require.NoError(t, err)
	assert.Equal(t, "WORKING-OLD", string(content))
	info, err := os.Stat(currentExe)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), info.Mode().Perm())

	assert.NoFileExists(t, updateBackupPath(currentExe))
	assert.NoFileExists(t, updateStagedPath(currentExe))
	assert.NoFileExists(t, updateScriptPath(currentExe))
	assert.NoFileExists(t, updateMarkerPath(currentExe))
}

func TestRollbackExecutable_NoBackup(t *testing.T) {
	dir := t.TempDir()
	currentExe := filepath.Join(dir, "goanime")
	require.NoError(t, os.WriteFile(currentExe, []byte("CURRENT"), 0o755))

	err := rollbackExecutable(currentExe)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no update backup")
	content, readErr := os.ReadFile(currentExe)
	require.NoError(t, readErr)
	assert.Equal(t, "CURRENT", string(content))
}

func TestRollbackExecutable_VerificationFailureKeepsCurrent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix rollback verification branch")
	}

	dir := t.TempDir()
	currentExe := filepath.Join(dir, "goanime")
	require.NoError(t, os.WriteFile(currentExe, []byte("CURRENT"), 0o755))
	require.NoError(t, os.WriteFile(updateBackupPath(currentExe), []byte("BACKUP"), 0o755))

	withVerifyUpdateBinary(t, func(string) error { return errors.New("backup corrupt") })

	err := rollbackExecutable(currentExe)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "left untouched")
	content, readErr := os.ReadFile(currentExe)
	require.NoError(t, readErr)
	assert.Equal(t, "CURRENT", string(content))
	assert.FileExists(t, updateBackupPath(currentExe))
}

func TestRollbackExecutable_DeferredUpdateKeepsBackup(t *testing.T) {
	dir := t.TempDir()
	currentExe := filepath.Join(dir, "goanime.exe")
	require.NoError(t, os.WriteFile(currentExe, []byte("CURRENT"), 0o755))
	require.NoError(t, os.WriteFile(updateBackupPath(currentExe), []byte("BACKUP"), 0o755))

	prevExe := osExecutableFn
	prevVerify := verifyUpdateBinaryFn
	prevReplace := replaceExecutableFn
	t.Cleanup(func() {
		osExecutableFn = prevExe
		verifyUpdateBinaryFn = prevVerify
		replaceExecutableFn = prevReplace
	})
	osExecutableFn = func() (string, error) { return currentExe, nil }
	verifyUpdateBinaryFn = func(string) error { return nil }
	replaceExecutableFn = func(string, string) error {
		return fmt.Errorf("helper started: %w", errUpdateDeferred)
	}

	require.NoError(t, Rollback())
	assert.FileExists(t, updateBackupPath(currentExe), "the Windows helper still needs the backup")
}
