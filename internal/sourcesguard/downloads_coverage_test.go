package sourcesguard

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// New files are covered in full. For shared files the mutation targets
// provide stable landmarks even in a shallow checkout. Supplying a base
// revision additionally checks every Go coverage block touching the diff.
var downloadFiles = []string{
	"internal/downloads/folders.go",
	"internal/tui/download_folders.go",
	"internal/downloads/library.go",
	"internal/handlers/library.go",
	"internal/tui/downloads.go",
	"internal/tui/downloads_dialog.go",
	"internal/tui/downloads_view.go",
	"internal/tui/nerv_scope.go",
	"internal/tui/nerv_series.go",
	"internal/util/downloads.go",
}

type lineSpan struct{ start, end int }
type downloadScope map[string][]lineSpan

var addedHunk = regexp.MustCompile(`(?m)^@@ -[0-9,]+ \+(\d+)(?:,(\d+))? @@`)

func addedLines(diff string) []lineSpan {
	var spans []lineSpan
	for _, h := range addedHunk.FindAllStringSubmatch(diff, -1) {
		start, _ := strconv.Atoi(h[1])
		n := 1
		if h[2] != "" {
			n, _ = strconv.Atoi(h[2])
		}
		if n > 0 {
			spans = append(spans, lineSpan{start, start + n - 1})
		}
	}
	return spans
}

func downloadCoverageScope(t *testing.T, root, base string) downloadScope {
	t.Helper()
	scope := downloadScope{}
	for _, file := range downloadFiles {
		scope[file] = nil
	}
	if runtime.GOOS == "windows" {
		scope["internal/tui/download_drives_windows.go"] = nil
	} else {
		scope["internal/tui/download_drives_unix.go"] = nil
	}
	for _, m := range downloadMutations {
		spans, exists := scope[m.file]
		if exists && len(spans) == 0 {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(m.file)))
		require.NoError(t, err)
		src := strings.ReplaceAll(string(raw), "\r\n", "\n")
		index := strings.Index(src, m.original)
		require.NotEqual(t, -1, index, m.name)
		line := 1 + strings.Count(src[:index], "\n")
		scope[m.file] = append(spans, lineSpan{line, line})
	}
	if base != "" {
		for file, spans := range scope {
			if len(spans) == 0 {
				continue
			}
			cmd := exec.CommandContext(t.Context(), "git", "diff", "--no-ext-diff", "--unified=0", "--end-of-options", base, "--", file)
			cmd.Dir = root
			diff, err := cmd.CombinedOutput()
			require.NoError(t, err, "%s", diff)
			scope[file] = append(spans, addedLines(string(diff))...)
		}
	}
	return scope
}

// Read exact statement counts, never rounded percentages. Go does not
// instrument declarations (e.g. color constants or glossary entries).
func downloadCoverage(profile string, scope downloadScope) (covered, total int, missing []string) {
	seen := map[string]bool{}
	for line := range strings.SplitSeq(profile, "\n") {
		file, rest, ok := strings.Cut(line, ":")
		if !ok || file == "mode" {
			continue
		}
		_, file, _ = strings.Cut(file, "/v2/")
		spans, ok := scope[file]
		if !ok {
			continue
		}
		seen[file] = true
		var from, to, c1, c2, n, hits int
		if _, err := fmt.Sscanf(rest, "%d.%d,%d.%d %d %d", &from, &c1, &to, &c2, &n, &hits); err != nil {
			missing = append(missing, "invalid block "+line)
			continue
		}
		selected := len(spans) == 0
		for _, s := range spans {
			if s.start <= to && s.end >= from {
				selected = true
				break
			}
		}
		if !selected || n == 0 {
			continue
		}
		total += n
		if hits > 0 {
			covered += n
		} else {
			missing = append(missing, fmt.Sprintf("%s:%d", file, from))
		}
	}
	for file := range scope {
		if !seen[file] {
			missing = append(missing, file+" missing from profile")
		}
	}
	sort.Strings(missing)
	return covered, total, missing
}

func TestDownloadFunctionsAreFullyCovered(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the package suites under coverage in the mutation job")
	}
	root := moduleRoot(t)
	scope := downloadCoverageScope(t, root, os.Getenv("GOANIME_COVER_BASE"))
	pkgs := map[string]bool{}
	for file := range scope {
		pkgs["./"+path.Dir(file)] = true
	}
	var packages []string
	for pkg := range pkgs {
		packages = append(packages, pkg)
	}
	sort.Strings(packages)
	profile := filepath.Join(t.TempDir(), "coverage.out")
	args := []string{"test", "-short", "-count=1", "-coverprofile=" + profile}
	cmd := exec.CommandContext(t.Context(), "go", append(args, packages...)...)
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", output)
	raw, err := os.ReadFile(profile)
	require.NoError(t, err)
	covered, total, gaps := downloadCoverage(string(raw), scope)
	t.Logf("%d/%d statements in the downloads and NERV scope", covered, total)
	require.Positive(t, total)
	assert.Empty(t, gaps)
	assert.Equal(t, total, covered)
}

func TestDownloadCoverageRejectsGaps(t *testing.T) {
	spans := addedLines("@@ -10 +10 @@\n@@ -20,0 +21,3 @@ example\n@@ -9,3 +3,0 @@\n")
	require.Equal(t, []lineSpan{{10, 10}, {21, 23}}, spans)
	scope := downloadScope{"new.go": nil, "shared.go": spans, "lost.go": nil}
	profile := "mode: atomic\nx/v2/new.go:1.1,2.1 2 1\nx/v2/new.go:3.1,4.1 1 0\nx/v2/shared.go:1.1,9.1 4 0\nx/v2/shared.go:9.2,11.1 3 1\nx/v2/shared.go:23.1,24.1 1 0\n"
	covered, total, gaps := downloadCoverage(profile, scope)
	assert.Equal(t, 5, covered)
	assert.Equal(t, 7, total)
	assert.Equal(t, []string{"lost.go missing from profile", "new.go:3", "shared.go:23"}, gaps)
	_, _, gaps = downloadCoverage("x/v2/new.go:bad block", downloadScope{"new.go": nil})
	assert.Equal(t, []string{"invalid block x/v2/new.go:bad block"}, gaps)
}
