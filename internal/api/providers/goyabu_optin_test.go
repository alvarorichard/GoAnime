package providers

import (
	"testing"

	"github.com/alvarorichard/Goanime/v2/internal/api/source"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Goyabu is the only source behind a bot gate (a Cloudflare managed challenge).
// It can only report itself blocked on a flagged network, so it stays out of
// the search rather than slowing every query.
//
// GOANIME_ENABLED_SOURCES=goyabu still forces it on for an unchallenged
// network, and GOANIME_DISABLED_SOURCES=goyabu still forces it off.

func goyabuDescriptor(t *testing.T) source.Descriptor {
	t.Helper()
	src, ok := source.Registered(source.Goyabu)
	require.True(t, ok, "the Goyabu provider is not registered any more")
	return src.Describe()
}

func TestGoyabu_IsOffByDefault(t *testing.T) {
	d := goyabuDescriptor(t)
	assert.True(t, d.DefaultDisabled,
		"Goyabu can only be blocked on a challenged network, so it must not join the search")
	assert.False(t, source.IsSearchEnabled(d),
		"with no opt-in, Goyabu must not join the search")
	// But it must still be RESOLVABLE, or an anime already saved as Goyabu
	// stops matching its own Kind and falls through to the URL — which is how
	// one of them resolved to AnimeFire while this was being written.
	assert.True(t, source.IsEnabled(d),
		"turning a source off must not make its existing entries route somewhere else")
}

func TestGoyabu_ComesBackWhenAskedFor(t *testing.T) {
	t.Setenv("GOANIME_ENABLED_SOURCES", "goyabu")
	assert.True(t, source.IsSearchEnabled(goyabuDescriptor(t)),
		"the opt-in must work, or this is a removal wearing a default's clothes")
}

// Disabled by default must still mean disable-able: the kill-switch has to win
// over an opt-in, so someone who enabled it globally can still turn it off for
// one run.
func TestGoyabu_KillSwitchStillWins(t *testing.T) {
	t.Setenv("GOANIME_ENABLED_SOURCES", "goyabu")
	t.Setenv("GOANIME_DISABLED_SOURCES", "goyabu")
	d := goyabuDescriptor(t)
	assert.False(t, source.IsSearchEnabled(d))
	assert.False(t, source.IsEnabled(d), "the kill-switch is the one that makes it unusable")
}

// The sources that carry the catalogue must NOT have picked up the same
// default. This is the test that fails if someone copies the descriptor.
func TestTheWorkingSourcesStayOn(t *testing.T) {
	for _, kind := range []source.SourceKind{source.AnimeFire, source.HiAnime, source.StartFlix} {
		src, ok := source.Registered(kind)
		require.Truef(t, ok, "%s is not registered", kind)
		d := src.Describe()
		assert.Falsef(t, d.DefaultDisabled, "%s must stay on by default", kind)
		assert.Truef(t, source.IsSearchEnabled(d), "%s must join the search with no opt-in", kind)
	}
}
