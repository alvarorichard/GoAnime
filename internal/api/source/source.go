package source

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/alvarorichard/Goanime/v2/internal/models"
)

// Descriptor is a source's self-declared identity (Model B).
// It carries the source's matching data plus an explicit
// Priority, so resolution order is deterministic data — never init() order.
type Descriptor struct {
	Kind        SourceKind
	Priority    int                // Lower value = matched first among non-explicit criteria
	Explicit    []string           // Values that may appear in anime.Source
	Tags        []string           // Lowercase tags in anime.Name, e.g. "[animefire]"
	URLMatchers []string           // Lowercase substrings to match in anime.URL
	MediaTypes  []models.MediaType // MediaType values that map to this source

	// DefaultDisabled marks a source that is OFF unless the user opts in via
	// GOANIME_ENABLED_SOURCES (ARCHITECTURE.md §7 S1). Use it for experimental
	// or fragile sources that shouldn't ship live. Independent of the always-
	// available GOANIME_DISABLED_SOURCES kill-switch.
	DefaultDisabled bool

	// Note is a short caveat the SOURCES screen shows beside the source
	// ("blocked by Cloudflare"), whatever its state. Empty when there is none.
	Note string

	// ProbeURL is the source's public homepage, used only to disambiguate a
	// search timeout: after a per-source deadline the dispatcher issues a quick
	// HEAD against it (netx.EnrichTimeoutWithProbe) so a 5xx / Cloudflare-origin
	// failure is reported as "site down" instead of a generic timeout. Leave
	// empty for opaque APIs or browser-gated sources, where a homepage probe is
	// not meaningful.
	ProbeURL string
}

// matchNonExplicit checks all match criteria except the explicit Source field.
// Resolve handles explicit matching in a separate first pass so the Source
// field always wins regardless of Priority ordering.
func (d Descriptor) matchNonExplicit(anime *models.Anime) (string, bool) {
	// Priority 2: MediaType
	if anime.MediaType != "" {
		for _, mt := range d.MediaTypes {
			if anime.MediaType == mt {
				return "MediaType=" + string(mt), true
			}
		}
	}

	// Priority 3: Name tags
	if anime.Name != "" {
		lower := strings.ToLower(anime.Name)
		for _, tag := range d.Tags {
			if strings.Contains(lower, tag) {
				return "tag " + tag, true
			}
		}
	}

	// Priority 4: URL patterns
	if anime.URL != "" {
		lowerURL := strings.ToLower(anime.URL)
		for _, pat := range d.URLMatchers {
			if strings.Contains(lowerURL, pat) {
				return "URL contains " + pat, true
			}
		}
	}

	return "", false
}

// matchURL checks whether a raw URL matches this descriptor's URL patterns.
func (d Descriptor) matchURL(url string) (string, bool) {
	if url == "" {
		return "", false
	}
	lower := strings.ToLower(url)
	for _, pat := range d.URLMatchers {
		if strings.Contains(lower, pat) {
			return "URL contains " + pat, true
		}
	}
	return "", false
}

// Source is a self-describing media source: identity (Describe) and behavior
// (Fetch*) live in one unit, registered from the source's own init().
type Source interface {
	Describe() Descriptor
	FetchEpisodes(ctx context.Context, anime *models.Anime) ([]models.Episode, error)
	FetchStreamURL(ctx context.Context, episode *models.Episode, anime *models.Anime, quality string) (string, error)
}

var (
	registryMu sync.RWMutex
	registry   = make(map[SourceKind]Source)
)

// Register adds a source to the registry. Called from init() in each source's
// package. Registering the same Kind again replaces the previous entry, so
// re-registration is safe in tests.
func Register(s Source) {
	if s == nil {
		panic("source: Register called with nil Source")
	}
	d := s.Describe()
	if d.Kind == "" {
		panic("source: Register called with empty Descriptor.Kind")
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[d.Kind] = s
}

// Registered returns the Source registered for kind, if any.
func Registered(kind SourceKind) (Source, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	s, ok := registry[kind]
	return s, ok
}

// Kinds returns every registered source kind, sorted. The SEARCHING screen
// lists wanted sources that sit out (off by default, disabled, cooling
// down), so it needs the full catalogue, not just the active fan-out.
func Kinds() []SourceKind {
	registryMu.RLock()
	kinds := make([]SourceKind, 0, len(registry))
	for k := range registry {
		kinds = append(kinds, k)
	}
	registryMu.RUnlock()
	slices.Sort(kinds)
	return kinds
}

// registeredByPriority returns a snapshot of the registry ordered by
// (Priority, Kind). The Kind tie-break keeps resolution deterministic even if
// two sources declare the same Priority. Config-disabled sources are dropped
// so they never resolve (S1 kill-switch).
func registeredByPriority() []Source {
	return filterEnabled(allByPriority())
}

// allByPriority is registeredByPriority before the kill-switch: every
// registered source, so the SOURCES screen can show the ones the environment
// switched off instead of letting them vanish unexplained.
func allByPriority() []Source {
	registryMu.RLock()
	srcs := make([]Source, 0, len(registry))
	for _, s := range registry {
		srcs = append(srcs, s)
	}
	registryMu.RUnlock()

	sort.Slice(srcs, func(i, j int) bool {
		di, dj := srcs[i].Describe(), srcs[j].Describe()
		if di.Priority != dj.Priority {
			return di.Priority < dj.Priority
		}
		return di.Kind < dj.Kind
	})
	return srcs
}

// SwapRegistryForTesting replaces the registry with the given sources and
// returns a restore func. Only for tests.
func SwapRegistryForTesting(srcs ...Source) (restore func()) {
	registryMu.Lock()
	old := registry
	registry = make(map[SourceKind]Source, len(srcs))
	for _, s := range srcs {
		registry[s.Describe().Kind] = s
	}
	registryMu.Unlock()

	return func() {
		registryMu.Lock()
		registry = old
		registryMu.Unlock()
	}
}
