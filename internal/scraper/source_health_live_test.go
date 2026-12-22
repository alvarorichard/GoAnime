//go:build sourcehealth

package scraper

import (
	"context"
	"testing"
	"time"

	"github.com/alvarorichard/Goanime/v2/internal/scraper/cfsolver"
)

func TestSourceHealthLive(t *testing.T) {
	for _, source := range healthTargets() {
		source := source
		t.Run(scraperDisplayName(source), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			result := CheckSourceHealth(ctx, source, DefaultHealthCheckQuery(source))
			switch result.Status {
			case SourceHealthHealthy:
				t.Logf("%s", result.Description)
			case SourceHealthSkipped:
				t.Skipf("%s", result.Description)
			case SourceHealthFailed:
				t.Fatalf("%s", result.Description)
			default:
				t.Fatalf("unknown source health status: %s", result.Status)
			}
		})
	}
}

// TestSourcePlaybackLive follows each source from search to the first bytes of
// video, which a search alone does not prove.
func TestSourcePlaybackLive(t *testing.T) {
	cfsolver.RegisterConfigured()
	for _, source := range healthTargets() {
		t.Run(scraperDisplayName(source), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()

			result := CheckSourcePlayback(ctx, source)
			switch result.Status {
			case SourceHealthHealthy:
				t.Logf("%s", result.Description)
			case SourceHealthSkipped:
				t.Skipf("%s", result.Description)
			default:
				t.Errorf("%s: %v", result.Description, result.Diagnostic)
			}
		})
	}
}
