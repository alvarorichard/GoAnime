package downloads

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Issue #247: GOANIME_DOWNLOAD_DIR is the default folder, over the saved one
// and under -o.
func TestEnvDir(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "AppData", "XDG_CONFIG_HOME"} {
		t.Setenv(key, home)
	}
	t.Setenv(EnvDir, "")
	lib, err := Open("")
	require.NoError(t, err)
	assert.Empty(t, lib.Chosen())
	require.NoError(t, lib.Save("~/Saved"))

	env, saved := filepath.Join(home, "Env"), filepath.Join(home, "Saved")
	t.Setenv(EnvDir, "~/Env")
	lib, err = Open("")
	require.NoError(t, err)
	assert.Equal(t, env, lib.Chosen())
	assert.Equal(t, env, lib.Destination())
	assert.Equal(t, []string{lib.Standard, env, saved}, lib.Roots())
	assert.NoDirExists(t, env, "a folder is created by the first download, not by starting")

	lib, err = Open("~/Once")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "Once"), lib.Destination())
	assert.Equal(t, env, lib.Default())

	t.Setenv(EnvDir, "/outside/home")
	lib, err = Open("")
	require.ErrorContains(t, err, EnvDir)
	assert.Equal(t, saved, lib.Destination(), "a refused folder leaves the saved one in use")
}
