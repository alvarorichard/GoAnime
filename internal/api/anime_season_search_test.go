package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSeasonSearchTerm(t *testing.T) {
	t.Parallel()

	const show = "Welcome to Demon School! Iruma kun"
	for name, want := range map[string]string{
		"[English] " + show + " Season 4":       show + " Season 4",
		"[PT-BR] " + show + " 4ª Temporada":     show + " Season 4",
		"[English] " + show + " 2nd Season":     show + " Season 2",
		"[English] " + show + " Season 2 (Dub)": show + " Season 2",
		"[English] " + show + " Season 1":       "",
		"[English] " + show:                     "",
		"[English] Mob Psycho 100":              "",
	} {
		assert.Equal(t, want, seasonSearchTerm(name, CleanTitle(name)), name)
	}
}
