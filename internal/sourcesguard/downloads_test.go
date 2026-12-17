package sourcesguard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Use the same overlay runner as SOURCES. Each change compiles against a
// clean control, with only the named regression test allowed to kill it.
type downloadMutation struct{ name, file, original, replacement, guard string }

var downloadMutations = []downloadMutation{
	{"volume-boundary", "internal/downloads/folders.go", "within(l.Saved, dir)", "within(l.Home, dir)", "TestSelectedVolumeCascade"},
	{"skip-write-check", "internal/downloads/library.go", "if checkWrite {", "if !checkWrite {", "TestFolderAccessFailures"},
	{"folder-filter", "internal/tui/download_folders.go", "strings.Contains(foldForMatch(row.label), query)", "strings.Contains(row.label, query)", "TestDownloadsFolderSearch"},
	{"forget-picker-position", "internal/tui/download_folders.go", "m.locations, m.rows, m.cursor = false, m.folderList, m.folderCursor", "m.locations, m.rows, m.cursor = false, m.folderList, 0", "TestDownloadsExploreWithArrows"},
	{"unmounted-drive", "internal/util/downloads.go", "if DownloadLibrary != nil {", "if false {", "TestLibraryDisconnectedVolume"},
	{"wrong-volume", "internal/player/player.go", "lib.MediaDir(filepath.Dir(cleaned))", "lib.Resolve(filepath.Dir(cleaned))", "TestLibrarySelectedDriveBoundary"},
	{"cli-ignores-save-error", "cmd/goanime/main.go", "fail(commandErr)", "_ = commandErr", "TestLibraryStartupCascade"},
	{"batch-loses-base", "internal/downloader/downloader.go", "filepath.Join(baseDir, safeAnimeName)", "filepath.Join(filepath.Dir(baseDir), safeAnimeName)", "TestLibraryFallbackDestination"},
	{"override-loses", "internal/downloads/library.go", "return l.Override", "return l.Standard", "TestSavedAndTemporaryDestinations"},
	{"forget-setting", "internal/downloads/library.go", "Encode(path)", "Encode(\"\")", "TestSavedAndTemporaryDestinations"},
	{"unsafe-parent", "internal/downloads/library.go", "!filepath.IsLocal(rel)", "rel == \"\"", "TestSaveRejectsFilesAndEscapes"},
	{"dedup", "internal/downloads/library.go", "seen[path] = true", "seen[path] = false", "TestLibraryScanCascade"},
	{"chronology", "internal/downloads/library.go", "b.Modified.Compare(a.Modified)", "a.Modified.Compare(b.Modified)", "TestLibraryScanCascade"},
	{"lost-commit", "internal/downloads/library.go", "return l.Saved", "return l.Standard", "TestSavedAndTemporaryDestinations"},
	{"handler-ignores-io", "internal/handlers/library.go", "return browseLibrary()", "_ = browseLibrary(); return nil", "TestLibraryHandlerCascade"},
	{"handler-loses-sizes", "internal/handlers/library.go", "total += v.Size", "total += 1", "TestLibraryHandlerCascade"},
	{"playback-label", "internal/playback/common.go", "EP.%02d\", episodeNum), loading", "EP.%02d\", episodeNum+1), loading", "TestNERVPlaybackCascade"},
	{"tv-briefing", "internal/playback/series.go", "if anime.IsTV() {", "if !anime.IsTV() {", "TestLibraryTVBackBeforePlayback"},
	{"fallback-drops-root", "internal/player/download.go", "downloadDir := filepath.Join(baseDir, safeAnimeName)", "downloadDir := filepath.Join(filepath.Dir(baseDir), safeAnimeName)", "TestLibraryTransferCascade"},
	{"mpv-separator", "internal/player/player.go", "exec.Command(paths[0], \"--\", path)", "exec.Command(paths[0], path)", "TestLocalVideoCommandBoundary"},
	{"completion-episode", "internal/player/player.go", "printEpisodeComplete(episodeNumberStr)\n\t\t\tprintDownloadLocation(episodePath)\n\n", "printEpisodeComplete(\"00\")\n\t\t\tprintDownloadLocation(episodePath)\n\n", "TestLibraryTransferCascade"},
	{"episode-index", "internal/player/scraper.go", "Episode: episodePickNum(episodes, i)", "Episode: i", "TestEpisodePickItems"},
	{"mixed-flags", "internal/util/downloads.go", "if n > 1 {", "if n > 2 {", "TestLibraryRequests"},
	{"missing-help", "internal/util/help.go", "\"--list-downloads\"", "\"--list-files\"", "TestLibraryHelpDocumentsFlags"},
	{"saved-notice", "internal/util/logger.go", "savedLocationStatus(tui.UIText(\"ARCHIVE\", \"ARQUIVO\"), path)", "savedLocationStatus(tui.UIText(\"ARCHIVE\", \"ARQUIVO\"), label)", "TestLibraryPreferencePriority"},
	{"cli-lost-command", "internal/util/util.go", "GlobalLibraryRequest = library", "GlobalLibraryRequest = LibraryRequest{}", "TestLibraryRequests"},
	{"old-scan-wins", "internal/tui/downloads.go", "v.owner == m && v.generation == m.generation", "v.owner == m", "TestDownloadsRefreshGeneration"},
	{"wrong-folder", "internal/tui/downloads.go", "m.confirm, m.pending = true, m.rows[m.cursor].path", "m.confirm, m.pending = true, m.dir", "TestDownloadsSelectHighlightedFolderAndReturn"},
	{"cancel-loses-draft", "internal/tui/downloads.go", "m.editing = m.enteringPath", "m.editing = false", "TestDownloadsChooseCancelAndReset"},
	{"wrong-sort", "internal/tui/downloads.go", "cmp.Compare(b.size, a.size)", "cmp.Compare(a.size, b.size)", "TestDownloadsNavigationAndSort"},
	{"silent-confirm", "internal/tui/downloads_dialog.go", "Definir como pasta padrão?", "Salvar?", "TestDownloadsNewDefaultPersistsAcrossSessions"},
	{"no-folder-action", "internal/tui/downloads_view.go", "Nova pasta padrão", "Novo destino", "TestDownloadsNewDefaultPersistsAcrossSessions"},
	{"picker-f4", "internal/tui/picker.go", "hints = append(hints, libraryHint())", "hints = append(hints, helpHint())", "TestDownloadsOverlayCascade"},
	{"home-f4", "internal/tui/search_home.go", "libraryHint(), hints[len(hints)-1]", "helpHint(), hints[len(hints)-1]", "TestDownloadsOverlayCascade"},
	{"wrong-gloss", "internal/tui/shell.go", "\"downloads\":   \"ダウンロード\"", "\"downloads\":   \"探索\"", "TestNERVLibraryIdentity"},
	{"clock-drift", "internal/tui/anim.go", "time.Second / 8", "time.Second / 4", "TestNERVAnimationMilestones"},
	{"boot-delay", "internal/tui/anim_nerv.go", "if frame >= 11 {", "if frame >= 12 {", "TestNERVAnimationMilestones"},
	{"first-frame", "internal/tui/loading.go", "frame = m.frame + 1", "frame = m.frame", "TestNERVWaitAndFirstLoadingFrame"},
	{"title-left", "internal/tui/nerv.go", "theme.Border.Render(\"──\") + theme.Selected.Render(label)", "theme.Border.Render(\"────\") + theme.Selected.Render(label)", "TestNERVRules"},
	{"early-emergency", "internal/tui/nerv.go", "emergency := p.position >= p.duration*0.9", "emergency := p.position >= p.duration*0.8", "TestNERVCountdownIsRedOnlyInTheLastTenth"},
	{"board-threshold", "internal/tui/nerv_home.go", "nervBoardMinWidth = 92", "nervBoardMinWidth = 93", "TestNERVAnimationMilestones"},
	{"framed-body", "internal/tui/shell.go", "return width, max(height-shellChromeHeight, 1)", "return width - 4, max(height-shellChromeHeight, 1)", "TestTheBodyIsNotFramedAndTheRulesAreQuiet"},
	{"linear-wipe", "internal/tui/nerv_screens.go", "remaining := span - step", "remaining := span", "TestNERVAnimationMilestones"},
	{"quiet-complete", "internal/tui/nerv_screens.go", "if failed {", "if !failed {", "TestTheNERVTransferScreen"},
	{"episode-board", "internal/tui/nerv_series.go", "\"%02d\", entry.item.Episode", "\"%02d\", entry.item.Episode+1", "TestSortieSelectionTracksOriginalEpisode"},
	{"archive-missing", "internal/tui/nerv_screens.go", "{\"DOWNLOADS\", \"DOWNLOADS\"}", "{\"ARCHIVE\", \"DOWNLOADS\"}", "TestNERVLibraryIdentity"},
}

func TestDownloadGuardKillsMutants(t *testing.T) {
	var mutants []mutant
	for _, m := range downloadMutations {
		pkg := "./" + filepath.ToSlash(filepath.Dir(m.file))
		mutants = append(mutants, mutant{name: m.name, edits: []codeEdit{{m.file, m.original, m.replacement}}, kills: map[string][]string{pkg: {m.guard}}})
	}
	runMutants(t, mutants)
}

// Check the catalog in short CI too. Drift, duplicate faults and no-op edits
// must fail even when the expensive mutation builds are disabled.
func TestDownloadMutationCatalog(t *testing.T) {
	root := moduleRoot(t)
	seen := map[string]bool{}
	files := map[string]bool{}
	for _, m := range downloadMutations {
		t.Run(m.name, func(t *testing.T) {
			for _, key := range []string{m.name, m.file + m.original + m.replacement} {
				assert.NotEmpty(t, key)
				assert.False(t, seen[key], "duplicate mutation")
				seen[key] = true
			}
			assert.NotEqual(t, m.original, m.replacement)
			assert.True(t, strings.HasPrefix(m.guard, "Test"))
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(m.file)))
			require.NoError(t, err)
			assert.Equal(t, 1, strings.Count(strings.ReplaceAll(string(raw), "\r\n", "\n"), m.original), "source changed in %s", m.file)
			files[m.file] = true
		})
	}
	assert.GreaterOrEqual(t, len(files), 28)
	assert.GreaterOrEqual(t, len(downloadMutations), 45)
}
