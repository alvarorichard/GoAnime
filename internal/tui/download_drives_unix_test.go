//go:build !windows

package tui

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadsMountedLocations(t *testing.T) {
	disk := t.TempDir()
	rows := mountedLocations([]string{filepath.Join(disk, "missing"), disk})
	require.Len(t, rows, 2)
	assert.Equal(t, "/", rows[0].path)
	assert.Equal(t, disk, rows[1].path)
}
