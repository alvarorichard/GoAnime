package themes

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCatalogListsBuiltinThenCustom(t *testing.T) {
	t.Parallel()
	fsys := NewMemFS()
	fsys.Files[themePath("mine.json")] = goodFile("mine")
	fsys.Files[themePath("bad.json")] = []byte("{")
	c := NewCatalog(testStore(fsys))

	all := c.All()
	require.Len(t, all, len(Builtin())+1)
	assert.Equal(t, DefaultName, all[0].Name)
	assert.Equal(t, "mine", all[len(all)-1].Name)
	assert.True(t, all[len(all)-1].Custom)

	def, ok := c.Lookup("  MINE ")
	require.True(t, ok)
	assert.Equal(t, "mine", def.Name)
	def, ok = c.Lookup("Nord")
	require.True(t, ok)
	assert.False(t, def.Custom)
	_, ok = c.Lookup("nope")
	assert.False(t, ok)

	require.Len(t, c.Problems(), 1)
	assert.NoError(t, c.LoadError())
	assert.Equal(t, testStore(fsys).FS, c.Store().FS)
}

func TestCatalogProblemsAreACopy(t *testing.T) {
	t.Parallel()
	fsys := NewMemFS()
	fsys.Files[themePath("bad.json")] = []byte("{")
	c := NewCatalog(testStore(fsys))
	got := c.Problems()
	got[0].Path = "changed"
	assert.NotEqual(t, "changed", c.Problems()[0].Path)
}

func TestCatalogReloadSeesEditedFiles(t *testing.T) {
	t.Parallel()
	fsys := NewMemFS()
	c := NewCatalog(testStore(fsys))
	assert.Len(t, c.All(), len(Builtin()))

	fsys.Files[themePath("new.json")] = goodFile("new")
	_, ok := c.Lookup("new")
	assert.False(t, ok, "nothing changes until Reload")
	c.Reload()
	_, ok = c.Lookup("new")
	assert.True(t, ok)

	// An edit that breaks the file turns it into a problem.
	fsys.Files[themePath("new.json")] = []byte("{")
	c.Reload()
	_, ok = c.Lookup("new")
	assert.False(t, ok)
	assert.Len(t, c.Problems(), 1)
}

func TestCatalogKeepsTheListWhenTheFolderCannotBeRead(t *testing.T) {
	t.Parallel()
	fsys := NewMemFS()
	fsys.Files[themePath("mine.json")] = goodFile("mine")
	c := NewCatalog(testStore(fsys))
	require.Len(t, c.All(), len(Builtin())+1)

	boom := errors.New("denied")
	dir, _ := testStore(fsys).Dir()
	fsys.ReadDirErr[dir] = boom
	c.Reload()
	assert.ErrorIs(t, c.LoadError(), boom)
	_, ok := c.Lookup("mine")
	assert.True(t, ok, "the previous list stays")

	delete(fsys.ReadDirErr, dir)
	c.Reload()
	assert.NoError(t, c.LoadError())
}

func TestCatalogWithoutAConfigFolderStillHasTheBuiltins(t *testing.T) {
	t.Parallel()
	c := NewCatalog(Store{FS: NewMemFS(), ConfigDir: func() (string, error) { return "", errors.New("no home") }})
	assert.Len(t, c.All(), len(Builtin()))
	assert.Error(t, c.LoadError())
}
