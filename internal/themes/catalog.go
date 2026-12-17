package themes

import (
	"sync"
)

// Catalog is every theme GoAnime can use right now: the built-in ones and the
// user's files. It is safe for concurrent use.
type Catalog struct {
	store Store

	mu       sync.RWMutex
	custom   []Def
	problems []Problem
	loadErr  error
}

// NewCatalog builds a catalog over a store and reads the user's files once.
func NewCatalog(store Store) *Catalog {
	c := &Catalog{store: store}
	c.Reload()
	return c
}

// Store is the store the catalog reads from.
func (c *Catalog) Store() Store { return c.store }

// Reload reads the user's theme files again, so a file edited while GoAnime
// runs shows up without a restart. The previous list is replaced only when the
// folder can be read.
func (c *Catalog) Reload() {
	defs, problems, err := c.store.LoadCustom()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadErr = err
	if err != nil {
		return
	}
	c.custom, c.problems = defs, problems
}

// All lists the built-in themes first, then the user's, each in order.
func (c *Catalog) All() []Def {
	c.mu.RLock()
	defer c.mu.RUnlock()
	all := Builtin()
	return append(all, c.custom...)
}

// Lookup finds a theme by name, ignoring case.
func (c *Catalog) Lookup(name string) (Def, bool) {
	name = CanonicalName(name)
	for _, d := range c.All() {
		if d.Name == name {
			return d, true
		}
	}
	return Def{}, false
}

// Problems lists the theme files that could not be used.
func (c *Catalog) Problems() []Problem {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]Problem(nil), c.problems...)
}

// LoadError is why the themes folder could not be read, if it could not.
func (c *Catalog) LoadError() error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.loadErr
}
