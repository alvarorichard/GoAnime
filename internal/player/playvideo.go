package player

import (
	"context"
	"errors"
	"fmt"
	neturl "net/url"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/alvarorichard/Goanime/v2/internal/api"
	"github.com/alvarorichard/Goanime/v2/internal/discord"
	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/scraper/providers/animesfhd"
	"github.com/alvarorichard/Goanime/v2/internal/tracking"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/upscaler"
	"github.com/alvarorichard/Goanime/v2/internal/util"
)

// ErrUserQuit is returned when the user chooses to quit the application
var ErrUserQuit = errors.New("user requested to quit application")

// ErrChangeAnime is returned when the user chooses to change anime
var ErrChangeAnime = errors.New("user requested to change anime")

// ErrBackToDownloadOptions is returned when user wants to go back to download options
var ErrBackToDownloadOptions = errors.New("back to download options")

// ErrStreamNotLoaded is returned when the player closed before the video
// started: the stream did not load (a dead host, an expired link). Offering
// "watch now" again would only replay the same address and wait as long again
// (issue #229), so the caller reports it and returns to the episode list.
var ErrStreamNotLoaded = errors.New("the player closed before the video started")

// errStayInPlayerMenu signals that a menu action was a no-op (playlist
// boundary hit or back from the episode picker). The in-player menu loop must
// keep running: returning nil here would unwind handleUserInput and surface
// the post-playback menu while mpv is still playing the current episode.
var errStayInPlayerMenu = errors.New("stay in player menu")

// dubSubTagRe strips parenthesized dub/sub tags from anime names for display
var dubSubTagRe = regexp.MustCompile(`\s*\((?i:Dublado|Legendado|SUB|DUB|Subbed|Dubbed)\)\s*`)

const defaultHLSReferer = "https://streameeeeee.site/"

// isDirectBloggerGoogleVideo reports whether u is a Blogger video on the
// googlevideo CDN itself (not our local proxy in front of one).
func isDirectBloggerGoogleVideo(u string) bool {
	parsed, err := neturl.Parse(strings.TrimSpace(u))
	if err != nil || !strings.HasSuffix(strings.ToLower(parsed.Hostname()), ".googlevideo.com") {
		return false
	}
	return parsed.Query().Get("source") == "blogger" // nosemgrep: go_sql_rule-concat-sqli -- URL query comparison, no SQL
}

func appendPlaybackRefererArgs(mpvArgs []string, videoURL string, isHLSStream bool) (args []string, refererURL string) {
	lowerURL := strings.ToLower(strings.TrimSpace(videoURL))
	if !strings.HasPrefix(lowerURL, "http://") && !strings.HasPrefix(lowerURL, "https://") {
		return mpvArgs, ""
	}

	referer := util.GetGlobalReferer()
	if referer == "" && isHLSStream {
		referer = defaultHLSReferer
	}

	if referer == "" {
		return mpvArgs, ""
	}
	headers := "Referer: " + referer
	if origin := util.GetGlobalOrigin(); origin != "" {
		headers += ",Origin: " + origin
	}
	return append(mpvArgs, "--http-header-fields="+headers), referer
}

// hlsAllowAllExtensionsArg relaxes ffmpeg's HLS segment-extension allowlist so
// mpv fetches segments served with disguised extensions (.js/.css/.woff, …).
// Some providers obfuscate their HLS segments this way AND serve the separate
// alternative-audio rendition's
// segments with the same disguised extensions. mpv's builtin ffmpeg only
// relaxes the check for the main variant (it auto-sets extension_picky=0), so
// the audio rendition stays blocked by the stricter `allowed_extensions`
// allowlist — the stream then plays video with NO audio. Forcing
// allowed_extensions=ALL lets the audio rendition load too. It only widens a
// check, never restricts, so it is safe for well-behaved HLS sources as well.
const hlsAllowAllExtensionsArg = "--demuxer-lavf-o=allowed_extensions=ALL"

// appendHLSDemuxerArgs adds HLS-specific demuxer options to mpvArgs when the
// stream is HLS, and returns mpvArgs unchanged otherwise.
func appendHLSDemuxerArgs(mpvArgs []string, isHLSStream bool) []string {
	if !isHLSStream {
		return mpvArgs
	}
	return append(mpvArgs, hlsAllowAllExtensionsArg)
}

// playbackArgsInput captures every decision that determines the mpv argument
// list. playVideo gathers these (some via interactive prompts, globals, and
// tracking side effects) and hands them to buildPlaybackArgs, so the actual
// argument assembly — including the HLS referer + allowed_extensions wiring that
// makes alternative-audio renditions play — is deterministic and unit-testable
// without launching mpv.
type playbackArgsInput struct {
	VideoURL         string
	IsHLS            bool
	Is9Anime         bool
	UpscalingEnabled bool
	ShaderArgs       []string
	Wayland          bool
	CanImpersonate   bool
	Title            string // "" → no --force-media-title
	IsMovieOrTV      bool
	AudioLang        string
	SubsLang         string
	SubArgs          []string
	ResumeTime       int
	// UserMPVConfig lets mpv load the user's own config. False keeps the
	// isolated --no-config profile. Upscaling always loads it (the shader
	// chain needs the user's GPU settings).
	UserMPVConfig bool
}

// videoOutputArg picks the mpv --vo chain for goos. mpv takes the first output
// in the list that initialises and skips names its build lacks ("Video output
// gpu-next not found!"), so one chain fits every mpv:
//   - gpu-next (libplacebo) leads: mpv's own default since 0.41, and since 0.39
//     macOS has no OpenGL context for the GPU outputs — they render only
//     through Vulkan on MoltenVK (macvk).
//   - gpu: mpv before 0.35 has no gpu-next, and it covers drivers gpu-next
//     can't start on.
//   - macOS: libmpv, which mpv runs as its OpenGL output (cocoa-cb) on a Mac
//     without MoltenVK.
//   - Windows: direct3d and sdl for VMs with no working OpenGL or Direct3D 11.
func videoOutputArg(goos string) string {
	switch goos {
	case "windows":
		return "--vo=gpu-next,gpu,direct3d,sdl"
	case "darwin":
		return "--vo=gpu-next,gpu,libmpv"
	default:
		return "--vo=gpu-next,gpu"
	}
}

func defaultVideoOutputArg() string { return videoOutputArg(runtime.GOOS) }

// buildPlaybackArgs assembles the full mpv argument list from resolved inputs.
// It is pure (no I/O, no globals, no prompts) so the exact argument set — and in
// particular that HLS streams carry BOTH the Referer header and the
// allowed_extensions=ALL demuxer flag — can be pinned by tests. Keep it in sync
// with StartVideo's own base args; this covers only the per-playback args.
func buildPlaybackArgs(in playbackArgsInput) []string {
	mpvArgs := []string{
		"--cache=yes",
		"--demuxer-max-bytes=300M",
		"--demuxer-readahead-secs=20",
		"--audio-display=no",
	}

	switch {
	case in.UpscalingEnabled:
		// Shader-based upscaling: no hw decode so shaders can process frames.
		// gpu-next leads the chain; a machine it can't start on still plays,
		// unscaled if only a non-GPU output works.
		mpvArgs = append(mpvArgs, defaultVideoOutputArg(), "--hwdec=no")
		mpvArgs = append(mpvArgs, in.ShaderArgs...)
	case in.UserMPVConfig:
		// The user's config decides profile and render quality, so no
		// --profile=fast or latency hacks here. hwdec and the VO chain stay:
		// they are what lets mpv start on machines where the default fails.
		mpvArgs = append(mpvArgs, "--hwdec=auto-safe", defaultVideoOutputArg())
	default:
		mpvArgs = append(mpvArgs,
			"--no-config",
			"--hwdec=auto-safe",
			// gpu-next first, then outputs for older mpv, Macs without
			// MoltenVK and Windows VMs, so playback starts instead of mpv
			// exiting before IPC.
			defaultVideoOutputArg(),
			"--profile=fast",
			"--video-latency-hacks=yes",
		)
	}

	if in.UpscalingEnabled || in.UserMPVConfig {
		mpvArgs = append(mpvArgs, userConfigGuardArgs()...)
	}

	if in.Wayland {
		mpvArgs = append(mpvArgs, "--gpu-context=wayland")
	}

	mpvArgs, playbackReferer := appendPlaybackRefererArgs(mpvArgs, in.VideoURL, in.IsHLS)
	// Relax the HLS segment-extension allowlist so alternative-audio renditions
	// with disguised segment extensions load (fixes video-plays-but-no-audio).
	mpvArgs = appendHLSDemuxerArgs(mpvArgs, in.IsHLS)

	// For 9Anime (Cloudflare-protected CDNs), route playback through yt-dlp with
	// Chrome TLS impersonation so ffmpeg's TLS fingerprint is not rejected.
	if in.IsHLS && in.Is9Anime {
		referer := playbackReferer
		if referer == "" {
			referer = defaultHLSReferer
		}
		mpvArgs = append(mpvArgs,
			"--script-opts=ytdl_hook-try_ytdl_first=yes",
			fmt.Sprintf("--ytdl-raw-options-append=referer=%s", referer),
		)
		if in.CanImpersonate {
			mpvArgs = append(mpvArgs, "--ytdl-raw-options-append=impersonate=chrome")
		}
	}

	// For googlevideo.com URLs served through our local Blogger proxy, disable
	// yt-dlp so mpv fetches from 127.0.0.1 directly.
	if strings.Contains(in.VideoURL, "127.0.0.1") && strings.Contains(in.VideoURL, "blogger_proxy") {
		mpvArgs = append(mpvArgs, "--ytdl=no")
	}

	// A direct Blogger googlevideo link (AnimesROLL) is signed for the
	// User-Agent that requested it; mpv's own ("libmpv") gets HTTP 403.
	if isDirectBloggerGoogleVideo(in.VideoURL) {
		mpvArgs = append(mpvArgs, "--user-agent="+downloadUserAgent)
	}

	if in.Title != "" {
		mpvArgs = append(mpvArgs, fmt.Sprintf("--force-media-title=%s", in.Title))
	}

	// Audio/subtitle language preferences only for movies/TV (FlixHQ etc.).
	if in.IsMovieOrTV {
		mpvArgs = append(mpvArgs,
			fmt.Sprintf("--alang=%s", in.AudioLang),
			fmt.Sprintf("--slang=%s", in.SubsLang),
		)
	}

	// External subtitle files, already gated and resolved by the caller.
	mpvArgs = append(mpvArgs, in.SubArgs...)

	// HLS resume is handled by seeking after start (--start is unreliable on HLS).
	if in.ResumeTime > 0 && !in.IsHLS {
		mpvArgs = append(mpvArgs, fmt.Sprintf("--start=+%d", in.ResumeTime))
	}

	return mpvArgs
}

// waitForVideoReady waits for the HLS video to be ready for playback
// Returns true if video is ready, false if timeout or mpv already exited.
func waitForVideoReady(socketPath string) bool {
	util.Debugf("Waiting for HLS video to be ready...")

	maxWait := 45 * time.Second // Generous for slow HLS streams
	pollInterval := 50 * time.Millisecond
	maxPollInterval := 200 * time.Millisecond
	startTime := time.Now()
	refusedStreak := 0

	// Alternate between two reliable properties each iteration
	// to reduce IPC overhead while covering both cases
	check := 0
	for time.Since(startTime) < maxWait {
		var (
			resp any
			err  error
		)
		switch check % 2 {
		case 0:
			// Check duration (most reliable for HLS)
			resp, err = mpvSendCommand(socketPath, []any{"get_property", "duration"})
			if err == nil {
				if d, ok := resp.(float64); ok && d > 0 {
					util.Debugf("HLS video ready (duration: %.0fs) after %.1fs", d, time.Since(startTime).Seconds())
					return true
				}
			}
		case 1:
			// Check time-pos (video is actually playing)
			resp, err = mpvSendCommand(socketPath, []any{"get_property", "time-pos"})
			if err == nil {
				if pos, ok := resp.(float64); ok && pos >= 0 {
					util.Debugf("HLS video playing (pos: %.1fs) after %.1fs", pos, time.Since(startTime).Seconds())
					return true
				}
			}
		}
		if err != nil && isMPVConnectionDead(err) {
			refusedStreak++
			// A few refused dials mean mpv already exited (bad args / bad stream).
			if refusedStreak >= 5 {
				util.Debugf("HLS wait aborted: mpv socket dead after %.1fs (%v)", time.Since(startTime).Seconds(), err)
				return false
			}
		} else {
			refusedStreak = 0
		}
		check++

		time.Sleep(pollInterval)
		// Grow poll interval gradually to reduce IPC chatter
		if pollInterval < maxPollInterval {
			pollInterval = min(pollInterval*13/10, maxPollInterval)
		}
	}
	util.Debugf("Timeout waiting for HLS video (%.1fs)", time.Since(startTime).Seconds())
	return false
}

// isMPVConnectionDead reports IPC failures that mean the player process is gone.
func isMPVConnectionDead(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "no such file") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "connection reset") ||
		// Windows names a pipe that no longer exists, or whose server went away,
		// in its own words (issue #229: the 45 s wait never noticed mpv was gone).
		strings.Contains(msg, "cannot find the file") ||
		strings.Contains(msg, "cannot find the path") ||
		strings.Contains(msg, "pipe has been ended") ||
		strings.Contains(msg, "pipe is being closed")
}

// playerGone reports whether the mpv behind socketPath has exited.
func playerGone(socketPath string) bool {
	_, err := mpvSendCommand(socketPath, []any{"get_property", "pid"})
	return err != nil && isMPVConnectionDead(err)
}

// seekToResumePosition seeks to the saved resume position for HLS streams
// This function is robust: it waits for video ready, seeks, and verifies the seek worked.
// It reports false only when the player closed before the video was ready.
func seekToResumePosition(socketPath string, resumeTime int) bool {
	if resumeTime <= 0 {
		return true
	}

	util.Debugf("HLS resume: will seek to %d seconds", resumeTime)

	// Wait for video to be fully ready first
	if !waitForVideoReady(socketPath) {
		if playerGone(socketPath) {
			util.Debugf("HLS resume: the player closed before the video was ready")
			return false
		}
		util.Debugf("HLS resume: video not ready after timeout, attempting seek anyway")
	}

	// Short stabilize pause after video is ready
	time.Sleep(100 * time.Millisecond)

	// Try seek with verification — 3 attempts is sufficient for HLS
	maxAttempts := 3
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		util.Debugf("HLS resume: seek attempt %d/%d to %d seconds", attempt, maxAttempts, resumeTime)

		// Method 1: seek absolute (works best with HLS)
		_, err := mpvSendCommand(socketPath, []any{"seek", float64(resumeTime), "absolute"})
		if err != nil {
			util.Debugf("HLS resume: seek absolute failed: %v, trying set_property", err)
			// Method 2: set_property time-pos
			_, _ = mpvSendCommand(socketPath, []any{"set_property", "time-pos", float64(resumeTime)})
		}

		// Wait for seek to settle
		time.Sleep(time.Duration(200*attempt) * time.Millisecond)

		// Verify position
		posResp, posErr := mpvSendCommand(socketPath, []any{"get_property", "time-pos"})
		if posErr == nil {
			if pos, ok := posResp.(float64); ok {
				// Allow 10 second tolerance for HLS streams
				if pos >= float64(resumeTime-10) {
					util.Debugf("HLS resume: SUCCESS - position is %.0f seconds (target: %d)", pos, resumeTime)
					return true
				}
				util.Debugf("HLS resume: position mismatch - got %.0f, want %d", pos, resumeTime)
			}
		} else {
			util.Debugf("HLS resume: could not get position: %v", posErr)
		}

		// Brief wait before retry
		if attempt < maxAttempts {
			time.Sleep(300 * time.Millisecond)
		}
	}

	util.Debugf("HLS resume: FAILED after %d attempts - video may start from beginning", maxAttempts)
	return true
}

// applySkipTimes applies skip times to an mpv instance
func applySkipTimes(socketPath string, episode *models.Episode) {
	var opts []string
	if episode.SkipTimes.Op.Start > 0 || episode.SkipTimes.Op.End > 0 {
		opts = append(opts, fmt.Sprintf("skip_op=%d-%d", episode.SkipTimes.Op.Start, episode.SkipTimes.Op.End))
	}
	if episode.SkipTimes.Ed.Start > 0 || episode.SkipTimes.Ed.End > 0 {
		opts = append(opts, fmt.Sprintf("skip_ed=%d-%d", episode.SkipTimes.Ed.Start, episode.SkipTimes.Ed.End))
	}

	if len(opts) > 0 {
		combinedOpts := strings.Join(opts, ",")
		_, cmdErr := mpvSendCommand(socketPath, []any{"set_property", "script-opts", combinedOpts})
		if cmdErr != nil {
			util.Debugf("Failed to apply skip times: %v. Command: set_property script-opts %s", cmdErr, combinedOpts)
		} else {
			util.Debugf("Skip times applied successfully: %s", combinedOpts)
		}
	} else {
		util.Debugf("No skip times available for episode %s", episode.Number)
	}
}

// showResumeDialog displays a compact dialog asking if user wants to resume playback.
// For movies (single-title playback) the wording avoids "episode N".
func showResumeDialog(episodeNum, timeSeconds int, isMovie bool) (bool, error) {
	return askToResume(tui.HasTerminal, confirmFn, episodeNum, timeSeconds, isMovie)
}

// askToResume asks the resume question through confirm. Without a terminal it
// fails fast instead of prompting: huh blocks on Windows console input headless.
func askToResume(
	hasTerminal func() bool,
	confirm func(title, description, yes, no string) (bool, error),
	episodeNum, timeSeconds int,
	isMovie bool,
) (bool, error) {
	if !hasTerminal() {
		return false, fmt.Errorf("no terminal: stdin is not a TTY")
	}
	resume, err := confirm(
		resumeTitle(episodeNum, timeSeconds, isMovie),
		"You can continue watching from where you left off.",
		"Yes, resume",
		"No, start from beginning",
	)
	if err != nil {
		return false, fmt.Errorf("error showing dialog: %w", err)
	}
	return resume, nil
}

// playVideo plays the video and manages interactions
// func playVideo(
// 	videoURL string,
// 	episodes []models.Episode,
// 	currentEpisodeNum int,
// 	anilistID int,
// 	updater *discord.RichPresenceUpdater,
// ) error {
// 	videoURL = strings.Replace(videoURL, "720pp.mp4", "720p.mp4", 1)
// 	util.Debugf("Video URL: %s", videoURL)

// 	currentEpisode, err := getCurrentEpisode(episodes, currentEpisodeNum)
// 	if err != nil {
// 		return fmt.Errorf("error getting current episode: %w", err)
// 	}

// 	mpvArgs := []string{
// 		"--hwdec=auto-safe",
// 		"--vo=gpu",
// 		"--profile=fast",
// 		"--cache=yes",
// 		"--demuxer-max-bytes=300M",
// 		"--demuxer-readahead-secs=20",
// 		"--no-config",
// 		"--video-latency-hacks=yes",
// 		"--audio-display=no",
// 	}

// 	tracker, resumeTime := initTracking(anilistID, currentEpisode, currentEpisodeNum)
// 	if resumeTime > 0 {
// 		mpvArgs = append(mpvArgs, fmt.Sprintf("--start=+%d", resumeTime))
// 	}

// 	skipDataChan := fetchAniSkipAsync(anilistID, currentEpisodeNum, currentEpisode)
// 	socketPath, err := StartVideo(videoURL, mpvArgs)
// 	if err != nil {
// 		return fmt.Errorf("failed to start video: %w", err)
// 	}

// 	applyAniSkipResults(skipDataChan, socketPath, currentEpisode, currentEpisodeNum)

// 	if updater != nil {
// 		initDiscordPresence(updater, socketPath, tracker, anilistID, currentEpisode, currentEpisodeNum)
// 		defer updater.Stop()
// 	}

// 	currentEpisodeIndex := findEpisodeIndex(episodes, currentEpisodeNum)
// 	if currentEpisodeIndex == -1 {
// 		return fmt.Errorf("episode %d not found in list", currentEpisodeNum)
// 	}

// 	preloadNextEpisode(episodes, currentEpisodeIndex)

// 	stopTracking := startTrackingRoutine(tracker, socketPath, anilistID, currentEpisode, currentEpisodeNum, updater)
// 	defer close(stopTracking)

// 	return handleUserInput(
// 		socketPath,
// 		episodes,
// 		currentEpisodeIndex,
// 		currentEpisodeNum,
// 		anilistID,
// 		updater,
// 		stopTracking,
// 		currentEpisode,
// 	)
// }

// playVideo plays the video and manages interactions
// playVideo plays the video and manages interactions
//
// malID is the MyAnimeList ID (used by the AniSkip API).
// anilistID is the AniList ID (used as the tracking/resume key).
// They are distinct identifiers — passing one in place of the other
// externalSubtitleArgs turns the tracks a source resolved into mpv --sub-file
// arguments, asking the user to choose first when that is warranted.
//
// The gate is "did a source give us tracks", not a list of source names. It
// used to be `wantsLangPrefs || is9Anime` — movies/TV and 9Anime —
// which meant any other source resolved its subtitles, stored them, and then
// had them silently dropped: never passed to mpv, with nothing said about it.
// HiAnime, which ships an English and a Brazilian Portuguese track per episode,
// hit exactly that. Both download paths already gate on the track count; this
// is the same rule, in the one place that did not follow it.
//
// 9Anime always prompts, per its own contract. Everyone else is only asked when
// there is an actual choice to make — one track needs no picker.
func externalSubtitleArgs(is9Anime bool) []string {
	if is9Anime {
		util.PromptSubtitleLanguage()
	} else if len(util.GetGlobalSubtitles()) > 1 {
		util.SelectSubtitles()
	}
	args := util.GetSubtitleArgs()
	if len(args) > 0 {
		util.Debugf("Added external subtitles: %v", args)
	}
	return args
}

// causes resume data to collide across sources.
func playVideo(
	videoURL string,
	episodes []models.Episode,
	currentEpisodeNum int,
	malID int,
	anilistID int,
	updater *discord.RichPresenceUpdater,
) error {
	timer := util.StartTimer("playVideo:Total")
	defer timer.Stop()
	defer StopBloggerProxy() // Clean up any Blogger video proxy
	util.PerfCount("video_plays")

	// Log the episode number and URL for debugging
	util.Debugf("Playing video for episode %d, URL: %s", currentEpisodeNum, videoURL)

	// Resolve Blogger video URLs to actual video streams
	if strings.Contains(videoURL, "blogger.com/video.g") {
		util.Debugf("Resolving Blogger video URL before playback...")
		resolved, err := extractBloggerGoogleVideoURL(videoURL)
		if err == nil && resolved != videoURL {
			util.Debugf("Blogger URL resolved to: %s", resolved)
			videoURL = resolved
		}
	}

	// Normalize video URL if necessary
	videoURL = strings.Replace(videoURL, "720pp.mp4", "720p.mp4", 1)

	// Get the current episode
	currentEpisode, err := getCurrentEpisode(episodes, currentEpisodeNum)
	if err != nil {
		return fmt.Errorf("error getting current episode: %w", err)
	}

	// Check if real-time upscaling is enabled
	shaderArgs := upscaler.GetMPVShaderArgs(upscaler.GetShaderMode())
	upscalingEnabled := len(shaderArgs) > 0

	// --- Gather every decision that drives the mpv argument list ------------
	// The heavy lifting (interactive prompts, globals, tracking) happens here;
	// the deterministic assembly is delegated to buildPlaybackArgs so the exact
	// arg set is unit-testable without launching mpv.

	isHLSStream := LooksLikeHLS(videoURL)

	// Determine the anime source for source-specific playback configuration.
	// Use the globally-stored anime source (set during stream resolution) so
	// that 9Anime is detected reliably even when Discord (and hence the
	// updater) is disabled.
	is9Anime := util.Is9AnimeSource()
	if !is9Anime && updater != nil && updater.GetAnime() != nil {
		is9Anime = updater.GetAnime().Source == "9Anime"
	}

	// MPV window title: clean anime name + season/episode (or just name for movies).
	titleSnap := snapshotMedia()
	title := ""
	if titleSnap.AnimeName != "" {
		// Display sanitizer, NOT the filename one: a window title may keep
		// colons etc. ("Need for Speed: O Filme" must not lose its ':').
		cleanName := util.SanitizeForDisplayTitle(titleSnap.AnimeName)
		// Also strip parenthesized dub/sub tags like (Dublado), (Legendado), (SUB)
		cleanName = dubSubTagRe.ReplaceAllString(cleanName, " ")
		cleanName = strings.TrimSpace(cleanName)
		if titleSnap.MediaType == "movie" {
			title = cleanName
		} else {
			title = fmt.Sprintf("%s S%02dE%02d", cleanName, titleSnap.AnimeSeason, currentEpisodeNum)
		}
	}

	// Audio/subtitle language preferences apply to movies/TV (StartFlix,
	// FlixHQ).
	isMovieOrTV := false
	if updater != nil && updater.GetAnime() != nil {
		anime := updater.GetAnime()
		isMovieOrTV = anime.IsMovieOrTV() || strings.Contains(strings.ToLower(anime.Source), "flixhq")
		// Update exact media type for download path organization.
		if anime.MediaType != "" && titleSnap.MediaType == "" {
			SetExactMediaType(string(anime.MediaType))
		}
	}
	wantsLangPrefs := isMovieOrTV

	audioLang, subsLang := "", ""
	if wantsLangPrefs {
		audioLang = util.GetGlobalAudioLanguage()
		if audioLang == "" {
			// Default: prefer Portuguese (Brazil), Portuguese, Spanish, English.
			audioLang = "pt-BR,pt,por,pb,ptbr,portuguese,spa,es,spanish,eng,en,english"
		}
		subsLang = util.GlobalSubsLanguage
		if subsLang == "" {
			subsLang = "pt-BR,pt,por,pb,ptbr,portuguese,spa,es,spanish,eng,en,english"
		}
		util.Debugf("Applying language preferences: audio=%s, subs=%s", audioLang, subsLang)
	}
	// A source that picked one of a playlist's audio tracks wins: without it
	// mpv plays the playlist's default.
	if track := util.GetStreamAudioTrack(); track != "" {
		audioLang = track
	}

	// External subtitle files, from whichever source resolved them.
	// The screen's header and UP NEXT panel read this context (tela 7).
	{
		source := util.GetGlobalAnimeSource()
		if updater != nil && updater.GetAnime() != nil && updater.GetAnime().Source != "" {
			source = updater.GetAnime().Source
		}
		nextLine := ""
		if !isMovieOrTV {
			nextLine = fmt.Sprintf(tui.UIText("Episode %d", "Episódio %d"), currentEpisodeNum+1)
		}
		util.SetSubtitleContext(titleSnap.AnimeName, source, "", nextLine)
	}
	subArgs := externalSubtitleArgs(is9Anime)

	// YtdlpCanImpersonate is only consulted on the 9Anime HLS path; keep the call
	// gated so non-9Anime playback doesn't pay for it.
	canImpersonate := false
	if isHLSStream && is9Anime {
		canImpersonate = util.YtdlpCanImpersonate()
	}

	userConfig := shouldLoadMPVUserConfig(os.Getenv, mpvUserConfigPresent)
	if userConfig {
		util.Debugf("mpv will load the user's configuration (%s=off to isolate it)", mpvConfigEnv)
	}

	wayland := runtime.GOOS == "linux" && os.Getenv("WAYLAND_DISPLAY") != ""
	if upscalingEnabled {
		util.Infof("Real-time Anime4K upscaling enabled: %s", upscaler.GetShaderModeName(upscaler.GetShaderMode()))
		util.Debugf("Shader args: %v", shaderArgs)
	}
	if wayland {
		util.Debugf("Wayland session detected — forcing gpu-context=wayland")
	}

	// Initialize tracking and check for resume time (may show a resume dialog).
	tracker, resumeTime := initTracking(anilistID, currentEpisode, currentEpisodeNum)
	mpvArgs := buildPlaybackArgs(playbackArgsInput{
		VideoURL:         videoURL,
		IsHLS:            isHLSStream,
		Is9Anime:         is9Anime,
		UpscalingEnabled: upscalingEnabled,
		ShaderArgs:       shaderArgs,
		Wayland:          wayland,
		CanImpersonate:   canImpersonate,
		Title:            title,
		IsMovieOrTV:      isMovieOrTV,
		AudioLang:        audioLang,
		SubsLang:         subsLang,
		SubArgs:          subArgs,
		ResumeTime:       resumeTime,
		UserMPVConfig:    userConfig,
	})

	// Fetch AniSkip data asynchronously (AniSkip API is keyed on MAL ID)
	skipDataChan := fetchAniSkipAsync(malID, currentEpisodeNum, currentEpisode)

	// Start the video with mpv
	mpvTimer := util.StartTimer("MPV:StartVideo")
	socketPath, err := StartVideo(videoURL, mpvArgs)
	mpvTimer.Stop()
	if err != nil {
		return fmt.Errorf("failed to start video: %w", err)
	}

	// For HLS streams, seek to resume position (includes waiting for video ready)
	hlsReady := true
	if isHLSStream && resumeTime > 0 {
		util.Debugf("HLS stream detected with resume time %d seconds", resumeTime)
		hlsTimer := util.StartTimer("HLS:SeekToResume")
		hlsReady = seekToResumePosition(socketPath, resumeTime)
		hlsTimer.Stop()
	} else if isHLSStream {
		// Just wait for video ready without seeking
		hlsTimer := util.StartTimer("HLS:WaitForReady")
		hlsReady = waitForVideoReady(socketPath)
		hlsTimer.Stop()
	}
	// The player gave up on the stream and closed. Say so, rather than opening a
	// menu for a player that is not there.
	if !hlsReady && playerGone(socketPath) {
		return ErrStreamNotLoaded
	}

	// Apply AniSkip results to skip intros/outros
	applyAniSkipResults(skipDataChan, socketPath, currentEpisode, currentEpisodeNum)

	// Show OSD message if upscaling is enabled
	if upscalingEnabled {
		showShaderOSD(socketPath)
	}

	// Initialize Discord Rich Presence if updater is provided
	if updater != nil {
		initDiscordPresence(updater, socketPath, tracker, anilistID, currentEpisode, currentEpisodeNum)
		defer updater.Stop()
	}

	// Find the current episode index in the episode list
	currentEpisodeIndex := findEpisodeIndex(episodes, currentEpisodeNum)
	if currentEpisodeIndex == -1 {
		return fmt.Errorf("episode %d not found in list", currentEpisodeNum)
	}

	// Preload the next episode for seamless playback
	preloadNextEpisode(episodes, currentEpisodeIndex)

	// Start tracking routine if tracker is available
	stopTracking := startTrackingRoutine(tracker, socketPath, anilistID, currentEpisode, currentEpisodeNum, updater)

	// Handle user input for interactive controls
	err = handleUserInput(
		socketPath,
		episodes,
		currentEpisodeIndex,
		currentEpisodeNum,
		malID,
		anilistID,
		updater,
		stopTracking,
		currentEpisode,
	)

	// Close the tracking channel if it's still open
	select {
	case <-stopTracking:
		// Channel already closed
	default:
		close(stopTracking)
	}

	return err
}

// getCurrentEpisode gets the current episode
// func getCurrentEpisode(episodes []models.Episode, num int) (*models.Episode, error) {
// 	if num < 1 || num > len(episodes) {
// 		return nil, fmt.Errorf("invalid episode number: %d", num)
// 	}
// 	return &episodes[num-1], nil
// }

// getCurrentEpisode retrieves the current episode based on the episode number
func getCurrentEpisode(episodes []models.Episode, num int) (*models.Episode, error) {
	numStr := fmt.Sprintf("%d", num)

	// First try: match by extracted episode number
	for i := range episodes {
		if ExtractEpisodeNumber(episodes[i].Number) == numStr {
			return &episodes[i], nil
		}
	}

	// Second try: match by Num field directly
	for i := range episodes {
		if episodes[i].Num == num {
			return &episodes[i], nil
		}
	}

	// Third try: match by Number field directly (for simple numeric cases)
	for i := range episodes {
		if episodes[i].Number == numStr {
			return &episodes[i], nil
		}
	}

	// Fourth try: check if we're within the bounds and use index-based access
	// This handles cases where episode numbering doesn't match exactly
	if num > 0 && num <= len(episodes) {
		return &episodes[num-1], nil
	}

	return nil, fmt.Errorf("episode %d not found", num)
}

// // initTracking initializes the tracking system
// func initTracking(anilistID int, episode *models.Episode, episodeNum int) (*tracking.LocalTracker, int) {
// 	if !tracking.IsCgoEnabled {
// 		if util.IsDebug {
// 			util.Debug("Tracking disabled: CGO not available")
// 		}
// 		return nil, 0
// 	}

// 	currentUser, err := user.Current()
// 	if err != nil {
// 		util.Errorf("Failed to get current user: %v", err)
// 		return nil, 0
// 	}

// 	var dbPath string
// 	if runtime.GOOS == "windows" {
// 		dbPath = filepath.Join(os.Getenv("LOCALAPPDATA"), "GoAnime", "tracking", "progress.db")
// 	} else {
// 		dbPath = filepath.Join(currentUser.HomeDir, ".local", "goanime", "tracking", "progress.db")
// 	}

// 	tracker := tracking.NewLocalTracker(dbPath)
// 	if tracker == nil {
// 		return nil, 0
// 	}

// 	progress, err := tracker.GetAnime(anilistID, episode.URL)
// 	if err != nil || progress == nil || progress.PlaybackTime <= 0 {
// 		return tracker, 0
// 	}

// 	// Always use the selected episodeNum for the dialog, but use the tracked PlaybackTime if available
// 	if ok, _ := showResumeDialog(episodeNum, progress.PlaybackTime); ok {
// 		util.Debugf("Resuming from saved time: %d seconds for episode %d", progress.PlaybackTime, episodeNum)
// 		return tracker, progress.PlaybackTime
// 	}

// 	return tracker, 0
// }

// cachedDBPath stores the database path so it is resolved only once.
var cachedDBPath string

// getTrackerDBPath returns the progress database path.
//
// The home directory comes from os.UserHomeDir, as it does for the log and
// download directories, so every file GoAnime writes follows HOME
// (USERPROFILE on Windows). It used to come from user.Current, which reads
// the account database and ignores HOME: a run with HOME pointed elsewhere
// kept writing watch history into the real home directory.
func getTrackerDBPath() string {
	if cachedDBPath != "" {
		return cachedDBPath
	}

	path := tracking.DBPath()
	if path == "" {
		util.Errorf("Failed to locate the home directory")
		return ""
	}
	cachedDBPath = path

	return cachedDBPath
}

// trackingKey builds an episode-specific tracking key so that each episode
// gets its own row in the database. Without this, sources that
// (where episode.URL is the anime ID, not the episode ID) would share a
// single tracking row across all episodes, causing stale resume times.
func trackingKey(episodeURL string, episodeNum int) string {
	return fmt.Sprintf("%s:ep%d", episodeURL, episodeNum)
}

// initTracking inicializa o sistema de rastreamento
func initTracking(anilistID int, episode *models.Episode, episodeNum int) (resultTracker *tracking.LocalTracker, resumePosition int) {
	if !tracking.IsCgoEnabled {
		if util.IsDebug {
			util.Debug("Tracking disabled: CGO not available")
		}
		return nil, 0
	}

	dbPath := getTrackerDBPath()
	if dbPath == "" {
		return nil, 0
	}

	// First check if we have a cached tracker (fast path)
	tracker := tracking.GetGlobalTracker()
	if tracker == nil {
		// Need to initialize - this is only slow the first time
		tracker = tracking.NewLocalTracker(dbPath)
		if tracker == nil {
			return nil, 0
		}
	}

	util.Debugf("Tracking lookup: anilistID=%d, key=%s", anilistID, trackingKey(episode.URL, episodeNum))

	progress, err := findProgress(tracker, anilistID, episode.URL, episodeNum)
	if err != nil {
		util.Debugf("Tracking lookup error: %v", err)
		return tracker, 0
	}
	return tracker, resumePositionFor(progress, episodeNum, takeResumeOverride, func(ep, seconds int) bool {
		ok, _ := showResumeDialog(ep, seconds, IsCurrentMediaMovie())
		return ok
	})
}

// progressStore is where watch progress is looked up.
type progressStore interface {
	GetAnime(anilistID int, allanimeID string) (*tracking.Anime, error)
}

// progressURLs lists the URLs an episode's progress may be saved under: its own
// and, for a source that changed host, the same page on the other host.
func progressURLs(episodeURL string) []string {
	urls := []string{episodeURL}
	if other, ok := animesfhd.AlternateURL(episodeURL); ok {
		urls = append(urls, other)
	}
	return urls
}

// findProgress looks the episode up under its own key first and, failing that,
// under the legacy key (the bare episode URL) older versions wrote, on every
// host the episode may have been saved from. A lookup error ends the search:
// the next key is only tried after a clean miss.
func findProgress(store progressStore, anilistID int, episodeURL string, episodeNum int) (*tracking.Anime, error) {
	urls := progressURLs(episodeURL)
	keys := make([]string, 0, 2*len(urls))
	for _, u := range urls {
		keys = append(keys, trackingKey(u, episodeNum))
	}
	keys = append(keys, urls...)
	for _, key := range keys {
		progress, err := store.GetAnime(anilistID, key)
		if err != nil {
			return nil, err
		}
		if progress != nil {
			return progress, nil
		}
	}
	return nil, nil
}

// resumePositionFor decides where playback starts from the saved progress:
// 0 for the beginning, otherwise the saved second.
//   - no progress, or none worth resuming (0 seconds or less), starts over;
//   - progress saved for another episode is ignored (some sources share one URL
//     across episodes, so episode 3's position must not be offered on episode 4);
//   - a pending override (the CONTINUE list) decides without asking;
//   - otherwise the user is asked.
func resumePositionFor(progress *tracking.Anime, episodeNum int, takeOverride func() (position int, fromStart, ok bool), ask func(episodeNum, seconds int) bool) int {
	if progress == nil || progress.PlaybackTime <= 0 {
		return 0
	}
	if progress.EpisodeNumber != episodeNum {
		util.Debugf("Tracking: saved progress is for episode %d, current is %d - skipping resume",
			progress.EpisodeNumber, episodeNum)
		return 0
	}
	if position, fromStart, ok := takeOverride(); ok {
		if fromStart {
			return 0
		}
		return position
	}
	if ask(episodeNum, progress.PlaybackTime) {
		return progress.PlaybackTime
	}
	return 0
}

// resumeClock words a position as "3m 5s", or "42s" under a minute.
func resumeClock(seconds int) string {
	if minutes := seconds / 60; minutes > 0 {
		return fmt.Sprintf("%dm %ds", minutes, seconds%60)
	}
	return fmt.Sprintf("%ds", seconds)
}

// resumeTitle is the resume question; a movie has no episode number to name.
func resumeTitle(episodeNum, seconds int, isMovie bool) string {
	if isMovie {
		return fmt.Sprintf(tui.UIText("Resume movie from %s?", "Retomar o filme a partir de %s?"), resumeClock(seconds))
	}
	return fmt.Sprintf(tui.UIText("Resume episode %d from %s?", "Retomar o episódio %d a partir de %s?"), episodeNum, resumeClock(seconds))
}

// InitTrackerAsync initializes the tracker in the background.
// Call this early in the application lifecycle to avoid delays later.
func InitTrackerAsync() {
	if !tracking.IsCgoEnabled {
		return
	}

	go func() {
		dbPath := getTrackerDBPath()
		if dbPath != "" {
			tracking.NewLocalTracker(dbPath)
		}
	}()
}

// aniSkipFetcher is the function used to fetch AniSkip skip-times data.
// It is exposed as a package-level variable so tests can swap it for a spy
// to verify which ID (MAL vs AniList) is being routed to the AniSkip API
// without making real network calls.
var aniSkipFetcher = api.GetAndParseAniSkipData

// fetchAniSkipAsync fetches AniSkip data in parallel.
// The AniSkip API is keyed by MyAnimeList (MAL) ID, not AniList ID.
func fetchAniSkipAsync(malID, episodeNum int, episode *models.Episode) chan error {
	ch := make(chan error, 1)
	go func() {
		err := aniSkipFetcher(malID, episodeNum, episode)
		ch <- err
	}()
	return ch
}

// showShaderOSD displays an OSD message confirming shaders are active
func showShaderOSD(socketPath string) {
	// Run in background to avoid blocking the main playback flow
	go func() {
		// Give mpv a moment to initialize its OSD subsystem
		time.Sleep(300 * time.Millisecond)

		modeName := upscaler.GetShaderModeName(upscaler.GetShaderMode())
		message := fmt.Sprintf("Anime4K Upscaling: %s\\nPress Shift+I twice for stats", modeName)

		// Show OSD message for 4 seconds
		_, err := mpvSendCommand(socketPath, []any{
			"show-text", message, 4000,
		})
		if err != nil {
			util.Debugf("Failed to show shader OSD: %v", err)
		}
	}()
}

// applyAniSkipResults applies AniSkip results asynchronously so MPV is not blocked.
// Skip times are applied as soon as the AniSkip data arrives (or after 2s timeout).
func applyAniSkipResults(ch chan error, socketPath string, episode *models.Episode, episodeNum int) {
	go func() {
		select {
		case err := <-ch:
			if err == nil {
				// Skip times are applied for every source. The extra
				// chapter-marker pass that used to run here was AllAnime-only
				// (gated on an AllAnime URL shape) and went with that source.
				applySkipTimes(socketPath, episode)
			} else {
				util.Debugf("AniSkip data unavailable for episode %d: %v", episodeNum, err)
			}
		case <-time.After(2 * time.Second):
			util.Debugf("Timeout fetching AniSkip data for episode %d", episodeNum)
		}
	}()
}

// initDiscordPresence initializes Discord presence
func initDiscordPresence(updater *discord.RichPresenceUpdater, socketPath string, tracker *tracking.LocalTracker, anilistID int, episode *models.Episode, episodeNum int) {
	updater.SetSocketPath(socketPath)
	updater.Start()

	go func() {
		waitForPlaybackStart(socketPath, updater)
		updateEpisodeDuration(socketPath, updater, tracker, anilistID, episode, episodeNum)
	}()
}

// waitForPlaybackStart waits for playback to start
func waitForPlaybackStart(socketPath string, updater *discord.RichPresenceUpdater) {
	maxAttempts := 30 // Max 30 seconds to wait
	for range maxAttempts {
		timePos, err := mpvSendCommand(socketPath, []any{"get_property", "time-pos"})
		if err == nil && timePos != nil && !updater.IsEpisodeStarted() {
			updater.SetEpisodeStarted(true)
			return
		}
		time.Sleep(1 * time.Second)
	}
	// Set as started anyway to avoid infinite loop
	updater.SetEpisodeStarted(true)
}

// updateEpisodeDuration updates the episode duration
func updateEpisodeDuration(socketPath string, updater *discord.RichPresenceUpdater, tracker *tracking.LocalTracker, anilistID int, episode *models.Episode, episodeNum int) {
	maxAttempts := 10 // Only try 10 times to get duration
	for range maxAttempts {
		if !updater.IsEpisodeStarted() {
			time.Sleep(2 * time.Second)
			continue
		}

		// If duration is already set, just update tracking and exit
		if updater.GetEpisodeDuration() > 0 {
			dur := updater.GetEpisodeDuration()
			updateTrackingWithDuration(tracker, anilistID, episode, episodeNum, dur)
			return
		}

		durationPos, err := mpvSendCommand(socketPath, []any{"get_property", "duration"})
		if err != nil || durationPos == nil {
			time.Sleep(2 * time.Second)
			continue
		}

		duration, ok := durationPos.(float64)
		if !ok || duration <= 0 {
			time.Sleep(2 * time.Second)
			continue
		}

		dur := time.Duration(duration * float64(time.Second))
		if dur < time.Second {
			dur = 24 * time.Minute
		}

		updater.SetEpisodeDuration(dur)
		updateTrackingWithDuration(tracker, anilistID, episode, episodeNum, dur)
		return
	}
}

// updateTrackingWithDuration updates the local tracker with episode info and duration
func updateTrackingWithDuration(tracker *tracking.LocalTracker, anilistID int, episode *models.Episode, episodeNum int, dur time.Duration) {
	if tracker != nil && dur > 0 {
		anime := trackingRecord(anilistID, episode, episodeNum, dur, snapshotMediaContext(), time.Now())
		if err := tracker.UpdateProgress(anime); err != nil {
			util.Errorf("Failed to update tracking: %v", err)
		}
	}
}

// trackingRecord is the row saved when an episode starts: what it is, which
// show and source it belongs to, and how long it is.
func trackingRecord(anilistID int, episode *models.Episode, episodeNum int, dur time.Duration, ctx mediaContext, now time.Time) tracking.Anime {
	return tracking.Anime{
		AnilistID:     anilistID,
		AllanimeID:    episode.URL,
		EpisodeNumber: episodeNum,
		Duration:      int(dur.Seconds()),
		Title:         getEpisodeTitle(episode.Title),
		AnimeTitle:    ctx.animeTitle,
		Source:        ctx.source,
		Audio:         ctx.audio,
		LastUpdated:   now,
	}
}

// getEpisodeTitle gets the episode title
func getEpisodeTitle(title models.TitleDetails) string {
	if title.English != "" {
		return title.English
	}
	if title.Romaji != "" {
		return title.Romaji
	}
	if title.Japanese != "" {
		return title.Japanese
	}
	return "No title"
}

// findEpisodeIndex finds the episode index
// func findEpisodeIndex(episodes []models.Episode, num int) int {
// 	episodeStr := strconv.Itoa(num)
// 	for i, ep := range episodes {
// 		if ExtractEpisodeNumber(ep.Number) == episodeStr {
// 			return i
// 		}
// 	}
// 	return -1
// }

// findEpisodeIndex finds the episode index based on the episode number
func findEpisodeIndex(episodes []models.Episode, num int) int {
	episodeStr := fmt.Sprintf("%d", num)

	// First try: match by extracted episode number
	for i, ep := range episodes {
		extractedNum := ExtractEpisodeNumber(ep.Number)
		if extractedNum == episodeStr {
			return i
		}
	}

	// Second try: match by Num field directly
	for i, ep := range episodes {
		if ep.Num == num {
			return i
		}
	}

	// Third try: match by Number field directly
	for i, ep := range episodes {
		if ep.Number == episodeStr {
			return i
		}
	}

	// Fourth try: use index-based access if within bounds
	if num > 0 && num <= len(episodes) {
		return num - 1
	}

	return -1 // Episode not found
}

// preloadable reports whether an episode address is a page the generic
// extractor can read ahead. Sources addressed by bare ids are not, and neither
// is Pluto TV: its address is an identifier the plutotv client resolves, and
// reading it as a page cost several seconds of the site's own app shell while
// the episode before it was starting to play.
func preloadable(episodeURL string) bool {
	if len(episodeURL) < 30 && !strings.Contains(episodeURL, "http") {
		return false
	}
	return !strings.Contains(strings.ToLower(episodeURL), "://pluto.tv/on-demand/") &&
		!strings.Contains(strings.ToLower(episodeURL), "://www.pluto.tv/on-demand/")
}

// preloadNextEpisode preloads the next episode
func preloadNextEpisode(episodes []models.Episode, currentIndex int) {
	if currentIndex+1 >= len(episodes) {
		return
	}

	nextEpisodeURL := episodes[currentIndex+1].URL
	if !preloadable(nextEpisodeURL) {
		return
	}

	// NOTE: We intentionally do NOT call GetVideoURLForEpisode here because it
	// may invoke extractActualVideoURL which contains an interactive (huh.Select)
	// quality picker. Running that in a background goroutine while the foreground
	// showPlayerMenu is also using huh.Select causes terminal corruption and
	// "user aborted" errors.  Preloading is a best-effort optimisation; if we
	// can't do it safely we just skip it.
	go func() {
		// Only extract the intermediate video source URL (no interactive prompt).
		url, err := extractVideoURL(nextEpisodeURL)
		if err == nil && url != "" {
			util.Debugf("Preloaded next episode source URL: %s", url)
		}
	}()
}

// startTrackingRoutine starts the tracking routine
// Optimized with adaptive update interval to reduce overhead
func startTrackingRoutine(tracker *tracking.LocalTracker, socketPath string, anilistID int, episode *models.Episode, episodeNum int, updater *discord.RichPresenceUpdater) chan struct{} {
	stopChan := make(chan struct{})
	if tracker == nil {
		return stopChan
	}

	go func() {
		// Start with faster updates, then slow down for efficiency
		ticker := time.NewTicker(3 * time.Second) // Increased from 2s to reduce overhead
		defer ticker.Stop()

		updateCount := 0
		for {
			select {
			case <-ticker.C:
				updateTracking(tracker, socketPath, anilistID, episode, episodeNum, updater)
				updateCount++
				// After 30 updates (~90 seconds), slow down to every 5 seconds
				if updateCount == 30 {
					ticker.Reset(5 * time.Second)
				}
			case <-stopChan:
				// Final update before stopping
				updateTracking(tracker, socketPath, anilistID, episode, episodeNum, updater)
				return
			}
		}
	}()

	return stopChan
}

// updateTracking updates tracking
func updateTracking(tracker *tracking.LocalTracker, socketPath string, anilistID int, episode *models.Episode, episodeNum int, updater *discord.RichPresenceUpdater) {
	timePos, err := mpvSendCommand(socketPath, []any{"get_property", "time-pos"})
	if err != nil || timePos == nil {
		return
	}

	position, ok := timePos.(float64)
	if !ok {
		return
	}

	duration := 1440 // Default duration in seconds (24 minutes)
	if updater != nil {
		episodeDur := updater.GetEpisodeDuration()
		if episodeDur > 0 {
			duration = int(episodeDur.Seconds())
		}
	}

	// Ensure duration is valid before updating tracking
	if duration <= 0 {
		duration = 1440 // Fallback to default
	}

	ctx := snapshotMediaContext()
	anime := tracking.Anime{
		AnilistID:     anilistID,
		AllanimeID:    trackingKey(episode.URL, episodeNum),
		EpisodeNumber: episodeNum,
		PlaybackTime:  int(position),
		Duration:      duration,
		Title:         getEpisodeTitle(episode.Title),
		AnimeTitle:    ctx.animeTitle,
		Source:        ctx.source,
		Audio:         ctx.audio,
		LastUpdated:   time.Now(),
	}

	if err := tracker.UpdateProgress(anime); err != nil {
		util.Errorf("Error updating tracking: %v", err)
	}
}

// playerMenuOption is one entry of the player menu: its label, the choice
// handleUserInput acts on, and the key that picks it at once.
type playerMenuOption struct {
	Label string
	Value string
	Key   string
}

// playerMenuOptions lists the player menu for a movie or a series. The track
// entries are offered only when mpv has something to choose between.
func playerMenuOptions(isMovie, audioChoice, subtitleChoice bool) []playerMenuOption {
	var options []playerMenuOption
	if isMovie {
		options = []playerMenuOption{
			{tui.UIText("Replay movie", "Rever filme"), "next", "r"},
			{tui.UIText("Change movie", "Trocar filme"), "change", "c"},
		}
	} else {
		options = []playerMenuOption{
			{tui.UIText("Next episode", "Próximo episódio"), "next", "n"},
			{tui.UIText("Previous episode", "Episódio anterior"), "previous", "p"},
			{tui.UIText("Select episode", "Escolher episódio"), "select", "e"},
			{tui.UIText("Change anime", "Trocar anime"), "change", "c"},
			{tui.UIText("Skip intro", "Pular abertura"), "skip", "s"},
		}
	}
	if audioChoice {
		options = append(options, playerMenuOption{tui.UIText("Audio track", "Faixa de áudio"), "audio", "a"})
	}
	if subtitleChoice {
		options = append(options, playerMenuOption{tui.UIText("Subtitles", "Legendas"), "subtitle", "t"})
	}
	return append(options,
		playerMenuOption{tui.UIText("← Back", "← Voltar"), "download_options", "esc"},
		playerMenuOption{tui.UIText("Exit", "Sair"), "quit", "q"},
	)
}

// playerTrackChoices reports whether mpv has more than one audio track and
// any subtitle track, which is when choosing one means something.
func playerTrackChoices(socketPath string) (audio, subtitles bool) {
	if socketPath == "" {
		return false, false
	}
	if tracks, err := GetAudioTracks(socketPath); err == nil {
		audio = len(tracks) > 1
	}
	if tracks, err := GetSubtitleTracks(socketPath); err == nil {
		subtitles = len(tracks) > 0
	}
	return audio, subtitles
}

// mpvProgress asks mpv where playback is, for the player menu's panel.
func mpvProgress(socketPath string) func() (position, duration float64, ok bool) {
	return func() (float64, float64, bool) {
		pos, err := mpvSendCommand(socketPath, []any{"get_property", "time-pos"})
		if err != nil {
			return 0, 0, false
		}
		dur, err := mpvSendCommand(socketPath, []any{"get_property", "duration"})
		if err != nil {
			return 0, 0, false
		}
		position, okPos := pos.(float64)
		duration, okDur := dur.(float64)
		return position, duration, okPos && okDur
	}
}

// nowPlayingPanel is the player menu's panel: what is playing and how far
// along it is, kept current while the menu is open.
func nowPlayingPanel(socketPath, animeName string, currentEpisodeNum int, isMovie bool) *tui.PickPanel {
	panel := &tui.PickPanel{
		Label: tui.UIText("Now playing", "Reproduzindo"),
		Gloss: "再生中",
		Title: tui.SingleLine(animeName),
	}
	if panel.Title == "" {
		panel.Title = "mpv"
	}
	if !isMovie && currentEpisodeNum > 0 {
		line := fmt.Sprintf(tui.UIText("Episode %d", "Episódio %d"), currentEpisodeNum)
		if tui.ShowJapanese() {
			line += fmt.Sprintf(" · 第%d話", currentEpisodeNum)
		}
		panel.Lines = []string{line}
	}
	if socketPath != "" {
		panel.Progress = mpvProgress(socketPath)
		panel.Live = true
	}
	return panel
}

// showPlayerMenu displays an interactive menu for player controls
func showPlayerMenu(socketPath, animeName string, currentEpisodeNum int) (string, error) {
	isMovie := IsCurrentMediaMovie()
	audio, subtitles := playerTrackChoices(socketPath)
	menuItems := playerMenuOptions(isMovie, audio, subtitles)

	items := make([]tui.PickItem, len(menuItems))
	for i, it := range menuItems {
		items[i] = tui.PickItem{Label: it.Label, Key: it.Key}
	}
	idx, err := tui.Pick(items, tui.PickOptions{
		Breadcrumb:   "Player",
		WindowTitle:  tui.UIText("GoAnime - Player", "GoAnime - Reprodução"),
		ItemSingular: tui.UIText("option", "opção"),
		ItemPlural:   tui.UIText("options", "opções"),
		Action:       tui.UIText("choose", "escolher"),
		Panel:        nowPlayingPanel(socketPath, animeName, currentEpisodeNum, isMovie),
	})

	if err != nil {
		if errors.Is(err, tui.ErrPickBack) {
			return "download_options", nil
		}
		if errors.Is(err, tui.ErrPickCancelled) {
			return "quit", nil
		}
		return "", fmt.Errorf("error showing menu: %w", err)
	}

	return menuItems[idx].Value, nil
}

// playerLoop holds what the in-player menu loop acts through. The real set
// talks to mpv and the terminal; tests swap in fakes, so the loop's routing
// can be exercised without either.
type playerLoop struct {
	send     func(socketPath string, command []any) (any, error)
	menu     func(socketPath, animeName string, episodeNum int) (string, error)
	next     func(newIndex int, episodes []models.Episode, malID, anilistID int, updater *discord.RichPresenceUpdater, stopTracking chan struct{}, socketPath string) error
	previous func(newIndex int, episodes []models.Episode, malID, anilistID int, updater *discord.RichPresenceUpdater, stopTracking chan struct{}, socketPath string) error
	selectEp func(episodes []models.Episode, malID, anilistID int, updater *discord.RichPresenceUpdater, stopTracking chan struct{}, socketPath string) error
	audio    func(socketPath string)
	subtitle func(socketPath string)
	skip     func(socketPath string, episode *models.Episode)
}

// realPlayerLoop is the set that talks to mpv and the terminal.
func realPlayerLoop() playerLoop {
	return playerLoop{
		send:     mpvSendCommand,
		menu:     showPlayerMenu,
		next:     playNextEpisode,
		previous: playPreviousEpisode,
		selectEp: selectEpisode,
		audio:    selectAudioTrack,
		subtitle: selectSubtitleTrack,
		skip:     skipIntro,
	}
}

// playerAnimeName is the name the player menu shows. The Discord updater
// only exists while Discord is running; the name HandleDownloadAndPlay stored
// is there either way.
func playerAnimeName(updater *discord.RichPresenceUpdater) string {
	if updater != nil && updater.GetAnime() != nil {
		if name := updater.GetAnime().Name; name != "" {
			return name
		}
	}
	return snapshotMedia().AnimeName
}

// handleUserInput manages user input
func handleUserInput(
	socketPath string,
	episodes []models.Episode,
	currentIndex int,
	currentEpisodeNum int,
	malID int,
	anilistID int,
	updater *discord.RichPresenceUpdater,
	stopTracking chan struct{},
	currentEpisode *models.Episode,
) error {
	return runPlayerMenu(realPlayerLoop(), socketPath, episodes, currentIndex, currentEpisodeNum, malID, anilistID, updater, stopTracking, currentEpisode)
}

// runPlayerMenu shows the player menu until a choice ends playback. Choices
// that stay in the menu (audio, subtitles, skip, or a next/previous/select
// that reports errStayInPlayerMenu) loop; every other outcome returns.
func runPlayerMenu(
	pl playerLoop,
	socketPath string,
	episodes []models.Episode,
	currentIndex int,
	currentEpisodeNum int,
	malID int,
	anilistID int,
	updater *discord.RichPresenceUpdater,
	stopTracking chan struct{},
	currentEpisode *models.Episode,
) error {
	animeName := playerAnimeName(updater)

	for {
		// Check if mpv is still running before showing the menu.
		// If mpv exited (e.g., due to a bad URL), quit gracefully instead of
		// showing a menu that the user cannot meaningfully interact with.
		if _, pingErr := pl.send(socketPath, []any{"get_property", "pid"}); pingErr != nil {
			util.Debugf("mpv process appears to have exited, returning to caller")
			return ErrBackToDownloadOptions
		}

		choice, err := pl.menu(socketPath, animeName, currentEpisodeNum)
		if err != nil {
			// If the menu was disrupted (e.g., by a concurrent terminal writer),
			// treat it as "go back" rather than a fatal error.
			util.Debugf("Player menu interrupted: %v", err)
			_, _ = pl.send(socketPath, []any{"quit"})
			return ErrBackToDownloadOptions
		}

		switch choice {
		case "download_options":
			// Stop playback and go back to download options
			_, _ = pl.send(socketPath, []any{"quit"})
			return ErrBackToDownloadOptions
		case "next":
			if err := pl.next(currentIndex+1, episodes, malID, anilistID, updater, stopTracking, socketPath); !errors.Is(err, errStayInPlayerMenu) {
				return err
			}
		case "previous":
			if err := pl.previous(currentIndex-1, episodes, malID, anilistID, updater, stopTracking, socketPath); !errors.Is(err, errStayInPlayerMenu) {
				return err
			}
		case "quit":
			_, _ = pl.send(socketPath, []any{"quit"})
			return ErrUserQuit
		case "change":
			_, _ = pl.send(socketPath, []any{"quit"})
			return ErrChangeAnime
		case "select":
			if err := pl.selectEp(episodes, malID, anilistID, updater, stopTracking, socketPath); !errors.Is(err, errStayInPlayerMenu) {
				return err
			}
		case "audio":
			pl.audio(socketPath)
		case "subtitle":
			pl.subtitle(socketPath)
		case "skip":
			pl.skip(socketPath, currentEpisode)
		}
	}
}

// playNextEpisode plays next episode
func playNextEpisode(newIndex int, episodes []models.Episode, malID, anilistID int, updater *discord.RichPresenceUpdater, stopTracking chan struct{}, socketPath string) error {
	if newIndex >= len(episodes) {
		fmt.Println(tui.UIText("You are on the last episode", "Você está no último episódio"))
		return errStayInPlayerMenu
	}
	return switchEpisode(newIndex, episodes, malID, anilistID, updater, stopTracking, socketPath)
}

// playPreviousEpisode plays previous episode
func playPreviousEpisode(newIndex int, episodes []models.Episode, malID, anilistID int, updater *discord.RichPresenceUpdater, stopTracking chan struct{}, socketPath string) error {
	if newIndex < 0 {
		fmt.Println(tui.UIText("You are on the first episode", "Você está no primeiro episódio"))
		return errStayInPlayerMenu
	}
	return switchEpisode(newIndex, episodes, malID, anilistID, updater, stopTracking, socketPath)
}

// selectEpisode allows selecting an episode
func selectEpisode(episodes []models.Episode, malID, anilistID int, updater *discord.RichPresenceUpdater, stopTracking chan struct{}, socketPath string) error {
	selectedURL, selectedNumStr, err := SelectEpisodeWithFuzzyFinder(episodes)
	if err != nil {
		// User selected back: keep the player menu open, mpv untouched
		if errors.Is(err, ErrBackRequested) {
			return errStayInPlayerMenu
		}
		return fmt.Errorf("failed to select episode: %w", err)
	}

	if idx := findSelectedEpisodeIndex(episodes, selectedURL, selectedNumStr); idx >= 0 {
		return switchEpisode(idx, episodes, malID, anilistID, updater, stopTracking, socketPath)
	}

	return fmt.Errorf("episode %s not found", selectedNumStr)
}

// findSelectedEpisodeIndex resolves a fuzzy-finder selection to a slice index.
// The episode number is matched before the URL because some sources
// use the anime ID as the URL of every episode, so a URL-only match always
// resolved to the first episode regardless of what the user picked.
func findSelectedEpisodeIndex(episodes []models.Episode, url, numStr string) int {
	for i := range episodes {
		if episodes[i].Number == numStr && episodes[i].URL == url {
			return i
		}
	}
	for i := range episodes {
		if episodes[i].Number == numStr {
			return i
		}
	}
	for i := range episodes {
		if episodes[i].URL == url {
			return i
		}
	}
	return -1
}

// switchEpisode switches between episodes
func switchEpisode(newIndex int, episodes []models.Episode, malID, anilistID int, updater *discord.RichPresenceUpdater, stopTracking chan struct{}, socketPath string) error {
	target := episodes[newIndex]
	targetNum, err := strconv.Atoi(ExtractEpisodeNumber(target.Number))
	if err != nil {
		return fmt.Errorf("invalid episode number: %w", err)
	}

	var anime *models.Anime
	if updater != nil {
		anime = updater.GetAnime()
	}

	// If no updater/anime context, try to synthesize from lastAnimeURL
	storedURL := getLastAnimeURL()
	if anime == nil && storedURL != "" {
		guessedSource := ""
		// Check global anime source first (most reliable, set during stream resolution)
		if src := util.GetGlobalAnimeSource(); src != "" {
			guessedSource = src
		} else if ref := util.GetGlobalReferer(); strings.Contains(ref, "rapid-cloud") {
			// Check global referer to detect 9Anime (uses rapid-cloud referer)
			guessedSource = "9Anime"
		}
		anime = &models.Anime{URL: storedURL, Source: guessedSource}
	}

	// switchEpisode runs inside the mpv key-event loop, which has no context
	// today; Background is the sanctioned placeholder until that loop is
	// context-aware.
	targetURL, err := GetVideoURLForEpisodeEnhanced(context.Background(), &target, anime)
	if err != nil {
		return fmt.Errorf("failed to get video URL: %w", err)
	}

	if updater != nil {
		updater.Stop()
	}

	close(stopTracking)
	_, _ = mpvSendCommand(socketPath, []any{"quit"})

	var newUpdater *discord.RichPresenceUpdater
	if updater != nil {
		duration := time.Duration(target.Duration) * time.Second
		newUpdater = discord.NewRichPresenceUpdater(
			updater.GetAnime(),
			updater.GetIsPaused(),
			updater.GetAnimeMutex(),
			updater.GetUpdateFreq(),
			duration,
			"",
			MpvSendCommand,
		)
		newUpdater.SetEpisodeStarted(false)
	}

	return playVideo(targetURL, episodes, targetNum, malID, anilistID, newUpdater)
}

// skipIntro skips the intro
func skipIntro(socketPath string, episode *models.Episode) {
	if episode.SkipTimes.Op.End > 0 {
		_, _ = mpvSendCommand(socketPath, []any{"seek", episode.SkipTimes.Op.End, "absolute"})
		fmt.Printf(tui.UIText("Intro skipped to %ds\n", "Abertura pulada até %ds\n"), episode.SkipTimes.Op.End)
	} else {
		fmt.Println(tui.UIText("Intro skip data not available", "Este episódio não informa onde a abertura termina"))
	}
}

// selectAudioTrack shows a menu to select audio track
func selectAudioTrack(socketPath string) {
	tracks, err := GetAudioTracks(socketPath)
	if err != nil {
		fmt.Printf(tui.UIText("Error getting audio tracks: %v\n", "Erro ao carregar as faixas de áudio: %v\n"), err)
		return
	}

	if len(tracks) == 0 {
		fmt.Println(tui.UIText("No audio tracks available", "Nenhuma faixa de áudio disponível"))
		return
	}

	currentID, _ := GetCurrentAudioTrack(socketPath)

	type trackOption struct {
		Item tui.PickItem
		ID   int
	}
	var trackItems []trackOption
	for _, track := range tracks {
		id := int(track["id"].(float64))

		// Build label with all available info
		var parts []string

		// Language
		lang := ""
		if l, ok := track["lang"].(string); ok && l != "" {
			lang = l
		}

		// Title (often contains language info)
		title := ""
		if t, ok := track["title"].(string); ok && t != "" {
			title = t
		}

		// Codec
		codec := ""
		if c, ok := track["codec"].(string); ok && c != "" {
			codec = c
		}

		// Channels (stereo, 5.1, etc.)
		channels := ""
		if ch, ok := track["demux-channels"].(string); ok && ch != "" {
			channels = ch
		} else if ch, ok := track["audio-channels"].(float64); ok {
			channels = fmt.Sprintf("%.0fch", ch)
		}

		// Build the label
		switch {
		case title != "":
			parts = append(parts, title)
		case lang != "":
			parts = append(parts, lang)
		default:
			parts = append(parts, fmt.Sprintf(tui.UIText("Audio %d", "Áudio %d"), id))
		}

		if codec != "" {
			parts = append(parts, codec)
		}
		if channels != "" {
			parts = append(parts, channels)
		}

		trackItems = append(trackItems, trackOption{Item: trackPickItem(id, parts, id == currentID), ID: id})
	}

	items := make([]tui.PickItem, len(trackItems))
	for i, it := range trackItems {
		items[i] = it.Item
	}
	idx, err := tui.Pick(items, tui.PickOptions{
		Breadcrumb:   "Player > Audio",
		WindowTitle:  tui.UIText("GoAnime - Audio Track", "GoAnime - Faixa de áudio"),
		ItemSingular: tui.UIText("track", "faixa"),
		ItemPlural:   tui.UIText("tracks", "faixas"),
	})
	if err != nil {
		return
	}

	selected := trackItems[idx].ID
	if err := SetAudioTrack(socketPath, selected); err != nil {
		fmt.Printf(tui.UIText("Error setting audio track: %v\n", "Erro ao alterar a faixa de áudio: %v\n"), err)
	} else {
		fmt.Printf(tui.UIText("Audio track changed to %d\n", "Áudio alterado para a faixa %d\n"), selected)
	}
}

// trackPickItem is a track's row: its name (title, else language) as the
// label, the track number and technical details at the right, and the mark
// of the track mpv is playing.
func trackPickItem(id int, parts []string, current bool) tui.PickItem {
	item := tui.PickItem{Label: fmt.Sprintf(tui.UIText("Track %d", "Faixa %d"), id)}
	if len(parts) > 0 {
		item.Label = tui.TrackLanguageLabel(parts[0])
		item.Details = strings.Join(append([]string{fmt.Sprintf(tui.UIText("Track %d", "Faixa %d"), id)}, parts[1:]...), " · ")
	}
	if current {
		item.Status = tui.PickCurrent
	}
	return item
}

// selectSubtitleTrack shows a menu to select subtitle track
func selectSubtitleTrack(socketPath string) {
	tracks, err := GetSubtitleTracks(socketPath)
	if err != nil {
		fmt.Printf(tui.UIText("Error getting subtitle tracks: %v\n", "Erro ao carregar as legendas: %v\n"), err)
		return
	}

	currentID, _ := GetCurrentSubtitleTrack(socketPath)

	type trackOption struct {
		Item tui.PickItem
		ID   int
	}
	var trackItems []trackOption
	// Add option to disable subtitles
	disable := tui.PickItem{Label: tui.UIText("Disable subtitles", "Desativar legendas")}
	if currentID == 0 {
		disable.Status = tui.PickCurrent
	}
	trackItems = append(trackItems, trackOption{Item: disable, ID: 0})

	for _, track := range tracks {
		id := int(track["id"].(float64))

		// Build label with all available info
		var parts []string

		// Language
		lang := ""
		if l, ok := track["lang"].(string); ok && l != "" {
			lang = l
		}

		// Title (often contains language info)
		title := ""
		if t, ok := track["title"].(string); ok && t != "" {
			title = t
		}

		// Build the label
		switch {
		case title != "":
			parts = append(parts, title)
		case lang != "":
			parts = append(parts, lang)
		default:
			parts = append(parts, fmt.Sprintf(tui.UIText("Subtitle %d", "Legenda %d"), id))
		}

		trackItems = append(trackItems, trackOption{Item: trackPickItem(id, parts, id == currentID), ID: id})
	}

	items := make([]tui.PickItem, len(trackItems))
	for i, it := range trackItems {
		items[i] = it.Item
	}
	idx, err := tui.Pick(items, tui.PickOptions{
		Breadcrumb:   "Player > Subtitles",
		WindowTitle:  tui.UIText("GoAnime - Subtitle Track", "GoAnime - Faixa de legenda"),
		ItemSingular: tui.UIText("track", "faixa"),
		ItemPlural:   tui.UIText("tracks", "faixas"),
	})
	if err != nil {
		return
	}

	selected := trackItems[idx].ID
	if selected == 0 {
		// Disable subtitles
		_, _ = mpvSendCommand(socketPath, []any{"set_property", "sid", "no"})
		fmt.Println(tui.UIText("Subtitles disabled", "Legendas desativadas"))
	} else {
		if err := SetSubtitleTrack(socketPath, selected); err != nil {
			fmt.Printf(tui.UIText("Error setting subtitle track: %v\n", "Erro ao alterar a legenda: %v\n"), err)
		} else {
			fmt.Printf(tui.UIText("Subtitle track changed to %d\n", "Legenda alterada para a faixa %d\n"), selected)
		}
	}
}
