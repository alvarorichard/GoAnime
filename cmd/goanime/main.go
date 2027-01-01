package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/alvarorichard/Goanime/v2/internal/api"
	"github.com/alvarorichard/Goanime/v2/internal/debugreport"
	"github.com/alvarorichard/Goanime/v2/internal/handlers"
	"github.com/alvarorichard/Goanime/v2/internal/logview"
	"github.com/alvarorichard/Goanime/v2/internal/player"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/cfsolver"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/updater"
	"github.com/alvarorichard/Goanime/v2/internal/util"
	"golang.org/x/term"
)

// Process boundaries used by the startup cascade. Library-only commands
// must return before any of the online services start.
var (
	exitProcess     = os.Exit
	registerSolver  = cfsolver.RegisterConfigured
	startTracker    = player.InitTrackerAsync
	warmPlayer      = player.PreWarmMPVPath
	warmClients     = util.PreWarmClients
	warmConnections = util.PreWarmConnections
)

func main() {
	// Exit code for scripts: 0 is success or a deliberate quit (help,
	// version, user cancel), 1 is any genuine error. Registered FIRST so
	// it runs LAST, after the cleanup below.
	exitCode := 0
	defer func() { exitProcess(exitCode) }()
	fail := func(err error) {
		fmt.Fprintf(os.Stderr, "Error: %v\n", util.ErrorHandler(err))
		exitCode = 1
	}

	// "goanime logs" only reads a file: it starts none of what the program
	// does, so it is answered before any of that is set up.
	if len(os.Args) > 1 && os.Args[1] == "logs" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		exitCode = logview.Main(ctx, os.Args[2:])
		return
	}

	// A double-click on Windows lands in conhost, which has no font fallback
	// and limited VT support; the TUI would degrade to ASCII. Hand a standalone
	// launch to Windows Terminal (installing it once if needed) and let this
	// process return. Shells and other ConPTY hosts keep their own terminal.
	if tui.RelaunchInWindowsTerminal() {
		return
	}
	tui.LoadInterfaceLanguage()

	// The color theme: GOANIME_THEME, else the one saved from the themes screen
	// or --set-theme. A theme file that cannot be read is reported and skipped.
	for _, warning := range tui.LoadTheme() {
		fmt.Fprintf(os.Stderr, "Warning: %s\n", warning)
	}

	// The sources the user switched on or off in the SOURCES screen. A file
	// that cannot be read is reported and ignored: sources keep their defaults.
	if err := util.LoadSavedSourcePrefs(); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v (using the default sources)\n", err)
	}

	// With --debug, record the machine, the terminal, the tools and each
	// provider's state in the log once it is open. Background: it never
	// delays the start.
	util.OnDebugSession(debugreport.Start)
	// A crash report carries the same environment, with or without --debug.
	util.SetReportCollector(debugreport.Report)

	// Enable ANSI/VT processing on Windows consoles (classic cmd.exe leaves it
	// off). Must run before any colored log/TUI output or users see raw escape
	// codes like ←[38;2;...m instead of colors. If enable fails, color paths
	// fall back to ASCII via tui.ConsoleColorProfile / SupportsANSI.
	_ = tui.EnableVirtualTerminal()
	// Decode classic consoles as UTF-8: GoAnime's UTF-8 bytes otherwise meet
	// the console's OEM code page (850/932/…) and Japanese or accented titles
	// arrive as mojibake. The restore hands the old page back on exit.
	restoreConsoleCP := tui.EnableUTF8Console()
	defer restoreConsoleCP()

	// Save terminal state so we can restore it on exit.
	// Libraries like promptui (readline) and go-fuzzyfinder (tcell) put the
	// terminal into raw mode; if the process is interrupted or exits abnormally
	// the terminal can be left in a broken state.
	//
	// restoreTerminal must run as the LAST terminal write on every exit path. On
	// Ctrl+C the huh spinner / Bubble Tea keeps rendering (re-hiding the cursor,
	// re-setting modes) while RunCleanup tears down the browser, so resetting
	// before that teardown lets the spinner re-corrupt the prompt. Running it after
	// RunCleanup — immediately before os.Exit — guarantees ours is the final write.
	restoreTerminal := func() {}
	if fd := os.Stdin.Fd(); fd <= math.MaxInt && term.IsTerminal(int(fd)) {
		intFd := int(fd)
		if origState, err := term.GetState(intFd); err == nil {
			restoreTerminal = func() {
				// Restore the saved raw-mode state, then emit a full set of
				// ANSI/DEC resets so an abnormal exit can't leave the shell prompt
				// broken — shifted by a leftover scroll region/margin, cursor
				// hidden, raw mouse bytes, or garbled colors. See
				// tui.TerminalResetSequence.
				_ = term.Restore(intFd, origState)
				tui.RestoreTerminalStdout()
				// Nothing is cleared: what the run printed last (--version,
				// --help, an error, "All episodes downloaded") is what the
				// user needs to read once the prompt is back. The reset keeps
				// the cursor below it, so the prompt never lands on top.
			}
		}
	}

	// Catch panics and log them instead of crashing silently. Restore the terminal
	// first so the crash message renders cleanly.
	defer func() {
		if r := recover(); r != nil {
			restoreTerminal()
			stack := debug.Stack()
			util.Errorf("GoAnime crashed: %v\n%s", r, stack)
			fmt.Fprintf(os.Stderr, "\nGoAnime crashed unexpectedly: %v\n", util.LogSafe(r))
			// Always saved, with or without --debug: the person who hit the
			// crash did not know to ask for a log.
			if path, err := util.WriteCrashReport(r, stack); err == nil {
				fmt.Fprintf(os.Stderr, "A crash report was saved to:\n  %s\nIt has no passwords or personal paths; please attach it to a bug report.\n", path)
			} else {
				fmt.Fprintf(os.Stderr, "The crash report could not be saved (%v).\n", err)
			}
			exitCode = 1
		}
	}()

	// Setup signal handling for graceful shutdown. Restore the terminal LAST, after
	// RunCleanup, so the spinner/browser teardown can't re-corrupt it afterward.
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	defer close(sigChan)
	defer signal.Stop(sigChan)
	go func() {
		if _, received := <-sigChan; !received {
			return
		}
		util.RunCleanup()
		restoreTerminal()
		os.Exit(130)
	}()

	// On normal return: RunCleanup runs first (registered later → LIFO), then
	// restoreTerminal runs last (registered earlier → LIFO).
	defer restoreTerminal()
	defer util.RunCleanup()

	// Start total execution timer
	timer := util.StartTimer("TotalExecution")
	defer timer.Stop()

	animeName, err := util.FlagParser()
	needsSource := err == nil || err == util.ErrDownloadRequested || err == util.ErrMovieDownloadRequested
	if needsSource || err == util.ErrLibraryRequested {
		if libraryErr := handlers.ConfigureDownloads(); libraryErr != nil {
			fail(libraryErr)
			return
		}
		if err == util.ErrLibraryRequested {
			if commandErr := handlers.HandleLibraryRequest(util.GlobalLibraryRequest, os.Stdout); commandErr != nil {
				fail(commandErr)
			}
			return
		}
	}

	// cfsolve, which cleared Cloudflare's gates, is unmaintained and no longer
	// does. It is used only when GOANIME_CFSOLVE_BIN asks for it; without it
	// Goyabu stays out of the search.
	registerSolver()

	// Initialize tracker early in background to avoid delays when playing movies
	startTracker()

	// Pre-warm mpv binary lookup so StartVideo doesn't block on filesystem search
	warmPlayer()

	// Pre-initialize HTTP clients in background so the first search doesn't pay
	// the Chrome TLS setup cost. The per-source scraper adapters are cheap, lazy
	// structs the Model B providers build on first use — no pre-warm needed.
	warmClients()
	warmConnections()

	// A --source that names no source is said so before anything is searched
	// or downloaded; it used to search every source without a word.
	if needsSource {
		if srcErr := api.CheckSourceSelector(util.GlobalSource); srcErr != nil {
			fail(srcErr)
			return
		}
	}
	if err != nil {
		// Check if error is update request
		if err == util.ErrUpdateRequested {
			if updateErr := handlers.HandleUpdateRequest(); updateErr != nil {
				fail(updateErr)
			}
			return

		}
		if err == util.ErrRollbackRequested {
			if rollbackErr := updater.Rollback(); rollbackErr != nil {
				fail(rollbackErr)
			}
			return
		}
		// Check if error is download request
		if err == util.ErrDownloadRequested {
			if downloadErr := handlers.HandleDownloadRequest(); downloadErr != nil {
				fail(downloadErr)
			}
			return
		}
		// Check if error is movie download request (FlixHQ/SFlix)
		if err == util.ErrMovieDownloadRequested {
			// Movie/TV download is currently a permanent stub that always
			// returns an explanatory error (scrapers removed) — log it
			// unconditionally.
			fail(handlers.HandleMovieDownloadRequest())
			return
		}
		// Check if error is a request to forget history
		if err == util.ErrClearRequested {
			if clearErr := handlers.HandleClearRequest(); clearErr != nil {
				fail(clearErr)
			}
			return
		}
		// Check if error is a theme command (--list-themes, --set-theme, --new-theme)
		if err == util.ErrThemeRequested {
			if themeErr := handlers.HandleThemeRequest(); themeErr != nil {
				fail(themeErr)
			}
			return
		}
		// Check if error is upscale request
		if err == util.ErrUpscaleRequested {
			if upscaleErr := handlers.HandleUpscaleRequest(); upscaleErr != nil {
				fail(upscaleErr)
			}
			return
		}
		// For help and version requests, just exit silently
		if err == util.ErrHelpRequested {
			return
		}
		fail(err)
		return
	}

	// Guarantee the Japanese font decision on every real launch. The probes
	// run once (sync.Once): install GoAnime Glyphs when no Japanese face is
	// accounted for, and log the note. No handler is trusted to be the only
	// possible path — the search home, a named search and the download and
	// update flags all ride through here. Plain mode does not probe, and
	// help/version already returned above, so a terminal-less or scripted
	// run pays nothing.
	tui.EnsureJapaneseDetected()

	// Handle normal playback mode: an empty name opens the SEARCH home
	// screen (tela 1) instead of searching blank.
	if animeName == "" {
		decision, homeErr := handlers.HandleSearchHome()
		if homeErr != nil {
			fail(homeErr)
			return
		}
		if decision.Cancelled {
			finishSuccessfulStart()
			return
		}
		if decision.Entry != nil {
			handlers.HandleContinue(decision)
			finishSuccessfulStart()
			return
		}
		if decision.Scope != "" {
			util.GlobalSource = decision.Scope
		}
		animeName = util.TreatingAnimeName(decision.Query)
	}
	handlers.HandlePlaybackMode(animeName)
	finishSuccessfulStart()
}

// finishSuccessfulStart removes the backup and staged files left by a
// previous --update only after this new binary completed a normal session.
// A crash, a signal or a failure before this point keeps the backup available
// for `goanime --rollback`.
func finishSuccessfulStart() {
	updater.CleanupAfterUpdate()
}
