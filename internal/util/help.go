package util

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

// Help styles, in the palette of goanime.online that the TUI shares
// (internal/tui/theme.go): ink ground, crimson as the only accent.
var (
	helpCrimson = lipgloss.Color("#A3001F") // the title block
	helpAccent  = lipgloss.Color("#FF5C70") // section titles, commands and options
	helpText    = lipgloss.Color("#E6EBF0") // descriptions
	helpMuted   = lipgloss.Color("#8E93A0") // parameters, examples, the subtitle
	helpLine    = lipgloss.Color("#34343F") // separators

	// Text styles
	titleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(helpCrimson).
			Bold(true).
			Padding(0, 1).
			MarginBottom(1).
			MarginLeft(2)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(helpMuted).
			PaddingBottom(1).
			MarginLeft(2)

	sectionTitleStyle = lipgloss.NewStyle().
				Foreground(helpAccent).
				Bold(true).
				PaddingLeft(2)

	commandStyle = lipgloss.NewStyle().
			Foreground(helpAccent).
			Bold(true).
			PaddingLeft(4)

	optionStyle = lipgloss.NewStyle().
			Foreground(helpAccent).
			Bold(true).
			PaddingLeft(4)

	parameterStyle = lipgloss.NewStyle().
			Foreground(helpMuted)

	descriptionStyle = lipgloss.NewStyle().
				Foreground(helpText).
				PaddingLeft(6).
				Width(80 - 6) // Adjust width for line wrapping

	exampleStyle = lipgloss.NewStyle().
			Foreground(helpMuted).
			PaddingLeft(8)

	separatorStyle = lipgloss.NewStyle().
			Foreground(helpLine)
)

// ShowBeautifulHelp displays a beautifully formatted help message
func ShowBeautifulHelp() {
	var helpContent strings.Builder

	// Program title
	helpContent.WriteString(titleStyle.Render("GoAnime - Beautiful Anime Streaming CLI"))
	helpContent.WriteString("\n")
	helpContent.WriteString(subtitleStyle.Render("Search, stream and download anime, movies and TV shows from the terminal."))
	helpContent.WriteString("\n\n")

	// Usage section
	helpContent.WriteString(separatorStyle.Render(strings.Repeat("─", 80)))
	helpContent.WriteString("\n")
	helpContent.WriteString(sectionTitleStyle.Render("Usage:"))
	helpContent.WriteString("\n")
	helpContent.WriteString(commandStyle.Render("  goanime"))
	helpContent.WriteString("\n")
	helpContent.WriteString(descriptionStyle.Render("    Interactive mode - search and select anime from a beautiful menu"))
	helpContent.WriteString("\n")
	helpContent.WriteString(commandStyle.Render("  goanime "))
	helpContent.WriteString(parameterStyle.Render("[options]"))
	helpContent.WriteString("\n")
	helpContent.WriteString(descriptionStyle.Render("    Run with specific options"))
	helpContent.WriteString("\n")
	helpContent.WriteString(commandStyle.Render("  goanime "))
	helpContent.WriteString(parameterStyle.Render("[options] [anime name]"))
	helpContent.WriteString("\n")
	helpContent.WriteString(descriptionStyle.Render("    Direct search for anime (use spaces, not hyphens)"))
	helpContent.WriteString("\n")
	helpContent.WriteString(exampleStyle.Render("Example: goanime \"one piece\" (not \"one-piece\")"))
	helpContent.WriteString("\n")
	helpContent.WriteString(commandStyle.Render("  goanime logs "))
	helpContent.WriteString(parameterStyle.Render("[-f] [-n N] [file]"))
	helpContent.WriteString("\n")
	helpContent.WriteString(descriptionStyle.Render("    Show the newest debug log in colour; -f follows it live and moves to the next session"))
	helpContent.WriteString("\n\n")

	// Options section
	helpContent.WriteString(separatorStyle.Render(strings.Repeat("─", 80)))
	helpContent.WriteString("\n")
	helpContent.WriteString(sectionTitleStyle.Render("Options:"))
	helpContent.WriteString("\n")
	addOption(&helpContent, "--debug", "Enable debug mode for detailed error information and performance metrics. Logs are saved to a file for easy sharing.")
	addOption(&helpContent, "--perf", "Enable performance profiling - shows timing metrics for all operations.")
	addOption(&helpContent, "--help / -h", "Display this beautiful help message with detailed usage information.")
	addOption(&helpContent, "--version", "Show version information and build details.")
	addOption(&helpContent, "--update", "Check for updates and update automatically to the latest version.")
	addOption(&helpContent, "--rollback", "Restore the executable saved by the last update and exit.")
	addOption(&helpContent, "-d", "Download mode - download specific episodes for offline viewing.")
	addOption(&helpContent, "-r", "Range download mode - download multiple episodes (use with -d or -dm).")
	addOption(&helpContent, "-a", "Download ALL episodes/seasons. Use with -d (anime) or -dm (TV/series/dorama).")
	addOption(&helpContent, "-dm", "Movie and TV download mode. Downloads a movie, or episodes of a TV show with -r, -a or --type tv.")
	addOption(&helpContent, "--source", "Search a single source: hianime, miruro, animefire, goyabu, animesdigital, anroll, animesfhd, startflix, topcine, pobreflix, pomfy, plutotv or animedrive; use movietv for movie/TV sources or ptbr for Portuguese sources. Default: search all enabled sources.")
	addOption(&helpContent, "--quality", "Specify video quality (best, worst, 720p, 1080p, etc.). Default: best.")
	addOption(&helpContent, "--type", "With -dm, set to tv to download one episode of a TV show instead of a movie. Takes the show, the season and the episode.")
	addOption(&helpContent, "--subs", "Preferred subtitle language for movies and TV shows. Default: english.")
	addOption(&helpContent, "--audio", "Preferred audio language, such as pt-BR or english. On HiAnime and Miruro, english picks the dub and japanese the subtitled track.")
	addOption(&helpContent, "--no-subs", "Disable subtitles.")
	addOption(&helpContent, "--download-menu", "Always show the episode options menu before playing (tela 6).")
	addOption(&helpContent, "--downloads", "Browse local downloads, play a video or choose a folder. F4 opens the same screen from Search or Episodes.")
	addOption(&helpContent, "--list-downloads", "Print downloaded videos, sizes and paths without opening the interface.")
	addOption(&helpContent, "--set-download-dir PATH", "Save a destination under your home folder for future downloads. Existing files stay in place. GOANIME_DOWNLOAD_DIR, if set, wins over it.")
	addOption(&helpContent, "--reset-download-dir", "Restore separate anime and movie folders without moving files.")
	addOption(&helpContent, "-o, --download-dir", "Output directory for downloads (default: ~/.local/goanime/downloads/anime/, or ~/.local/goanime/downloads/movies/ with -dm). Must be inside your home folder. Files use Plex naming: Anime - S01E01.mp4.")
	addOption(&helpContent, "--clear-continue", "Empty the CONTINUE list of the home screen (the watch history) and exit. Asks first; add --yes to skip the question.")
	addOption(&helpContent, "--clear-recent", "Empty the RECENT searches of the home screen and exit. Asks first; add --yes to skip the question.")
	addOption(&helpContent, "--clear-history", "Empty both the CONTINUE list and the RECENT searches, and exit. Asks first; add --yes to skip the question.")
	addOption(&helpContent, "--yes / -y", "With --clear-*, do not ask before clearing (needed when there is no terminal to ask on).")
	addOption(&helpContent, "--plain", "Plain interface: no colors, no Japanese glosses, ASCII marks (also with NO_COLOR, TERM=dumb or GOANIME_PLAIN=1).")
	addOption(&helpContent, "--theme", "Color theme for this run: goanime (default), high-contrast, dracula, nord, gruvbox, catppuccin, tokyo-night, solarized-dark, solarized-light, evangelion, evangelion-unit01, evangelion-unit02, evangelion-classic, evangelion-01-classic, evangelion-02-classic, or one of your own. Same as GOANIME_THEME=name. The evangelion themes animate; GOANIME_NO_ANIMATION=1 keeps them still. Press F3 on the home screen to pick one while GoAnime runs.")
	addOption(&helpContent, "--list-themes", "List the color themes and the folder for your own, and exit.")
	addOption(&helpContent, "--set-theme", "Save a color theme as the default and exit.")
	addOption(&helpContent, "--new-theme", "Create a theme file to edit and exit. It starts from --theme-base, or from the theme in use.")
	addOption(&helpContent, "--theme-base", "With --new-theme, the theme the new file starts from.")
	helpContent.WriteString("\n")

	// Upscale Options section
	helpContent.WriteString(separatorStyle.Render(strings.Repeat("─", 80)))
	helpContent.WriteString("\n")
	helpContent.WriteString(sectionTitleStyle.Render("Upscale Options (Anime4K):"))
	helpContent.WriteString("\n")
	addOption(&helpContent, "--upscale", "Upscale mode - enhance video/image quality using Anime4K algorithm.")
	addOption(&helpContent, "--upscale-output", "Output path for upscaled file (default: input_upscaled.ext).")
	addOption(&helpContent, "--upscale-scale", "Upscale factor (1-4, default: 2x).")
	addOption(&helpContent, "--upscale-passes", "Number of processing passes (1-8, default: 2).")
	addOption(&helpContent, "--upscale-fast", "Use fast mode (lower quality but faster processing).")
	addOption(&helpContent, "--upscale-hq", "Use high quality mode (slower but better results).")
	addOption(&helpContent, "--upscale-gpu", "Use GPU encoding for video output (if available).")
	addOption(&helpContent, "--upscale-bitrate", "Video bitrate for output (default: 8M).")
	addOption(&helpContent, "--upscale-workers", "Number of parallel workers (default: CPU cores).")
	helpContent.WriteString("\n")

	// Features section
	helpContent.WriteString(separatorStyle.Render(strings.Repeat("─", 80)))
	helpContent.WriteString("\n")
	helpContent.WriteString(sectionTitleStyle.Render("Features:"))
	helpContent.WriteString("\n")

	addFeature(&helpContent, "Multi-Source Support", "Stream from HiAnime, Miruro, AnimeFire, AnimesDigital, AnimesROLL, AnimesFHD, AnimeDrive, StartFlix, TopCine, Pobreflix and Pluto TV, with direct MP4 playback where the source offers it.")
	addFeature(&helpContent, "Smart Search", "Intelligent search with fuzzy matching and suggestions.")
	addFeature(&helpContent, "Quality Selection", "Choose video quality from multiple available sources.")
	addFeature(&helpContent, "Batch Downloads", "Download single episodes, ranges, or entire seasons for offline viewing.")
	addFeature(&helpContent, "Interactive Controls", "Beautiful terminal interface with keyboard navigation.")
	addFeature(&helpContent, "Discord Rich Presence", "Show your friends what you're watching.")
	addFeature(&helpContent, "Progress Tracking", "Keep track of your watch progress and episode history.")
	addFeature(&helpContent, "Skip Intro", "Skip the opening from the player menu, using AniSkip timestamps.")
	addFeature(&helpContent, "Anime4K Upscaling", "Enhance video and image quality using the Anime4K algorithm.")
	helpContent.WriteString("\n")

	// Examples section
	helpContent.WriteString(separatorStyle.Render(strings.Repeat("─", 80)))
	helpContent.WriteString("\n")
	helpContent.WriteString(sectionTitleStyle.Render("Examples:"))
	helpContent.WriteString("\n")
	addExample(&helpContent, "goanime", "Start interactive mode")
	addExample(&helpContent, "goanime \"attack on titan\"", "Search directly for Attack on Titan")
	addExample(&helpContent, "goanime --debug \"naruto\"", "Search with debug information")
	addExample(&helpContent, "goanime --update", "Check for updates and update automatically")
	addExample(&helpContent, "goanime --rollback", "Restore the executable saved before the last update")
	addExample(&helpContent, "goanime --version", "Show version information")
	addExample(&helpContent, "goanime -d \"one piece\" 1", "Download episode 1 of One Piece")
	addExample(&helpContent, "goanime -d -r \"naruto\" 1-5", "Download episodes 1-5 of Naruto")
	addExample(&helpContent, "goanime -d --source hianime \"bleach\" 10", "Download from HiAnime specifically")
	addExample(&helpContent, "goanime -d --quality 720p \"demon slayer\" 1", "Download in 720p quality")
	addExample(&helpContent, "goanime -d --source animefire --quality best \"jujutsu kaisen\" 5", "Use AnimeFire with best quality")
	addExample(&helpContent, "goanime -d -a \"one piece\"", "Download ALL episodes of One Piece")
	addExample(&helpContent, "goanime -d -o ~/Anime \"one piece\" 1", "Download to custom directory with Plex naming")
	addExample(&helpContent, "goanime -d -r -o ~/Videos/anime \"naruto\" 1-12", "Download range to custom directory")
	addExample(&helpContent, "goanime -dm \"interstellar\"", "Download a movie")
	addExample(&helpContent, "goanime -dm -r \"dark\" 1 1-5", "Download episodes 1-5 of season 1 of a TV show")
	addExample(&helpContent, "goanime -dm --type tv \"dark\" 1 5", "Download episode 5 of season 1 of a TV show")
	addExample(&helpContent, "goanime -dm -a \"dark\"", "Download every season of a TV show")
	addExample(&helpContent, "GOANIME_ENABLED_SOURCES=goyabu goanime \"naruto\"", "Turn on Goyabu (off by default: it sits behind a Cloudflare challenge)")
	helpContent.WriteString("\n")

	// Upscale Examples section
	helpContent.WriteString(separatorStyle.Render(strings.Repeat("─", 80)))
	helpContent.WriteString("\n")
	helpContent.WriteString(sectionTitleStyle.Render("Upscale Examples (Anime4K):"))
	helpContent.WriteString("\n")
	addExample(&helpContent, "goanime --upscale video.mp4", "Upscale video to 2x resolution")
	addExample(&helpContent, "goanime --upscale image.png", "Upscale image to 2x resolution")
	addExample(&helpContent, "goanime --upscale --upscale-hq video.mp4", "High quality upscale (4 passes)")
	addExample(&helpContent, "goanime --upscale --upscale-fast video.mp4", "Fast upscale (lower quality)")
	addExample(&helpContent, "goanime --upscale --upscale-scale 4 video.mp4", "Upscale to 4x resolution")
	addExample(&helpContent, "goanime --upscale --upscale-output out.mp4 video.mp4", "Specify output path")
	addExample(&helpContent, "goanime --upscale --upscale-gpu video.mp4", "Use GPU hardware encoding")
	helpContent.WriteString("\n")

	// Footer
	helpContent.WriteString(separatorStyle.Render(strings.Repeat("─", 80)))
	helpContent.WriteString("\n")
	helpContent.WriteString(subtitleStyle.Render("For more information, visit: https://github.com/alvarorichard/GoAnime"))
	helpContent.WriteString("\n")
	helpContent.WriteString(subtitleStyle.Render("Made with love for anime lovers everywhere"))
	helpContent.WriteString("\n\n")

	// Print the complete help content
	fmt.Print(helpContent.String())
}

// Helper functions for building help content
func addOption(builder *strings.Builder, opt, desc string) {
	builder.WriteString(optionStyle.Render("  " + opt))
	builder.WriteString("\n")
	builder.WriteString(descriptionStyle.Render("    " + desc))
	builder.WriteString("\n")
}

func addFeature(builder *strings.Builder, feature, desc string) {
	builder.WriteString(commandStyle.Render("  " + feature))
	builder.WriteString("\n")
	builder.WriteString(descriptionStyle.Render("    " + desc))
	builder.WriteString("\n")
}

func addExample(builder *strings.Builder, cmd, desc string) {
	builder.WriteString(commandStyle.Render("  " + cmd))
	builder.WriteString("\n")
	builder.WriteString(descriptionStyle.Render("    " + desc))
	builder.WriteString("\n")
}
