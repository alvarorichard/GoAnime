package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/downloads"
	"github.com/alvarorichard/Goanime/v2/internal/util/leakcheck"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLibraryStartupCascade(t *testing.T) {
	baseline := leakcheck.Count(t)
	t.Cleanup(func() { leakcheck.AssertNoNewLeaks(t, baseline) })
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "AppData", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	original, exit, register, install := os.Args, exitProcess, registerSolver, installSolver
	tracker, mpv, clients, connections := startTracker, warmPlayer, warmClients, warmConnections
	t.Cleanup(func() {
		os.Args, exitProcess, registerSolver, installSolver = original, exit, register, install
		startTracker, warmPlayer, warmClients, warmConnections = tracker, mpv, clients, connections
	})
	var calls []string
	record := func(name string) func() { return func() { calls = append(calls, name) } }
	registerSolver = func() bool { calls = append(calls, "register"); return false }
	installSolver = record("install")
	startTracker = record("tracker")
	warmPlayer = record("mpv")
	warmClients = record("clients")
	warmConnections = record("connections")
	var code int
	exitProcess = func(n int) { code = n }
	run := func(want int, args ...string) {
		t.Helper()
		code = -1
		os.Args = append([]string{"goanime"}, args...)
		main()
		assert.Equal(t, want, code, args)
	}
	run(0, "--set-download-dir", "~/Shows")
	lib, err := downloads.Open("")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "Shows"), lib.Saved)
	run(0, "--list-downloads")
	run(1, "--list-downloads", "-o", "~/../outside")
	run(1, "--set-download-dir", "~/../outside")
	run(0, "--reset-download-dir")
	lib, err = downloads.Open("")
	require.NoError(t, err)
	assert.Empty(t, lib.Saved)
	assert.Empty(t, calls, "a local operation started network or player services")
	run(1, "--source", "no-such-source-in-tests", "fixture")
	assert.Equal(t, []string{"register", "install", "tracker", "mpv", "clients", "connections"}, calls)
}
