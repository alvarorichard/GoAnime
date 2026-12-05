package downloader

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/progress"
	tea "charm.land/bubbletea/v2"
	"github.com/alvarorichard/Goanime/v2/internal/api"
	"github.com/alvarorichard/Goanime/v2/internal/api/providers/metadata"
	"github.com/alvarorichard/Goanime/v2/internal/models"
	"github.com/alvarorichard/Goanime/v2/internal/player"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/util"
	"github.com/lrstanley/go-ytdlp"
)

// DownloadConfig holds configuration for download operations
type DownloadConfig struct {
	AnimeURL   string
	OutputDir  string
	NumThreads int
	Concurrent int             // Number of concurrent episode downloads
	AnimeName  string          // Anime name for Plex-compatible file naming
	Season     int             // Season number (default: 1)
	Meta       *util.MediaMeta // External IDs and year for Plex/Jellyfin folder naming
}

// EpisodeDownloader handles episode download operations
type EpisodeDownloader struct {
	config    DownloadConfig
	episodes  []models.Episode
	anime     *models.Anime            // Store anime data for enhanced API calls
	seasonMap []metadata.SeasonMapping // AniList-based absolute→season map
	opts      downloaderOptions        // optional test injections (nil-safe via helpers)
}

// progressSender abstracts the subset of *tea.Program needed by the download
// pipeline. tea.Program satisfies this interface implicitly. Tests inject a
// mock sender so they can drive the pipeline without requiring a TTY.
type progressSender interface {
	Send(tea.Msg)
	Quit()
	Run() (tea.Model, error)
}

// downloaderOptions holds injectable dependencies. All fields are optional;
// the corresponding helper method falls back to a production default when the
// field is nil. Tests set these via SetTestHooks (test-only constructor).
type downloaderOptions struct {
	httpClient *http.Client                   // override SafeTransport client
	sleep      func(time.Duration)            // override time.Sleep (skip waits)
	newSender  func(tea.Model) progressSender // override tui.NewProgram

	videoURL func(episodeURL string) (string, error)                         // override player.GetVideoURLForEpisode
	scan     func(a ...any) (int, error)                                     // override fmt.Scanln (the prompts' input)
	play     func(path string, args []string) (socketPath string, err error) // override player.StartVideo
	install  func(ctx context.Context) error                                 // override the yt-dlp install
}

// ensureYtDlp makes sure the yt-dlp binary is there, downloading it on first
// use. A failed download is an error, not a panic: the host can be offline or
// GitHub can answer 5xx, and neither may take the whole app down.
func (d *EpisodeDownloader) ensureYtDlp(ctx context.Context) error {
	if d.opts.install != nil {
		return d.opts.install(ctx)
	}
	if _, err := ytdlp.Install(ctx, nil); err != nil {
		return fmt.Errorf("install yt-dlp: %w", err)
	}
	return nil
}

// httpClient returns the injected HTTP client when set, else builds the
// production SafeTransport client. Centralises construction so tests can
// substitute a loopback-friendly client.
func (d *EpisodeDownloader) httpClient() *http.Client {
	if d.opts.httpClient != nil {
		return d.opts.httpClient
	}
	return &http.Client{
		Transport: api.SafeTransport(10 * time.Minute),
		Timeout:   0,
	}
}

// sleepFn invokes the injected sleep function when set, else time.Sleep.
// Tests inject a no-op to make pipeline tests deterministic.
func (d *EpisodeDownloader) sleepFn(dur time.Duration) {
	if d.opts.sleep != nil {
		d.opts.sleep(dur)
		return
	}
	time.Sleep(dur)
}

// newSender returns a progressSender for the given model. Production wraps
// tui.NewProgram; tests inject a mock that does not require a TTY.
func (d *EpisodeDownloader) newSender(m tea.Model) progressSender {
	if d.opts.newSender != nil {
		return d.opts.newSender(m)
	}
	return tui.NewProgram(m)
}

// resolveVideoURL returns the stream URL of an episode page.
func (d *EpisodeDownloader) resolveVideoURL(episodeURL string) (string, error) {
	if d.opts.videoURL != nil {
		return d.opts.videoURL(episodeURL)
	}
	return player.GetVideoURLForEpisode(episodeURL)
}

// scanln reads one line of input for the prompts.
func (d *EpisodeDownloader) scanln(a ...any) (int, error) {
	if d.opts.scan != nil {
		return d.opts.scan(a...)
	}
	return fmt.Scanln(a...)
}

// startVideo opens a local file in the player.
func (d *EpisodeDownloader) startVideo(path string, args []string) (string, error) {
	if d.opts.play != nil {
		return d.opts.play(path, args)
	}
	return player.StartVideo(path, args)
}

// NewEpisodeDownloader creates a new episode downloader
func NewEpisodeDownloader(episodes []models.Episode, animeURL string) *EpisodeDownloader {
	return NewEpisodeDownloaderWithAnime(episodes, animeURL, nil)
}

// NewEpisodeDownloaderWithAnime creates a new episode downloader with anime data for enhanced API support
func NewEpisodeDownloaderWithAnime(episodes []models.Episode, animeURL string, anime *models.Anime) *EpisodeDownloader {
	// Determine anime name and season
	animeName := ""
	season := 1
	if anime != nil && anime.Name != "" {
		animeName = anime.Name
	}

	// Allow override from global download request
	if util.GlobalDownloadRequest != nil {
		if util.GlobalDownloadRequest.AnimeName != "" && animeName == "" {
			animeName = util.GlobalDownloadRequest.AnimeName
		}
		if util.GlobalDownloadRequest.SeasonNum > 0 {
			season = util.GlobalDownloadRequest.SeasonNum
		}
	}

	// Build MediaMeta from anime data for Plex/Jellyfin-compatible folder naming
	var meta *util.MediaMeta
	if anime != nil {
		meta = &util.MediaMeta{
			OfficialTitle: anime.OfficialTitle(),
			Year:          anime.Year,
			TMDBID:        anime.TMDBID,
			IMDBID:        anime.IMDBID,
			AnilistID:     anime.AnilistID,
			MalID:         anime.MalID,
		}
	}
	// Also check global player state for metadata set during enrichment
	if meta == nil {
		meta = player.GetMediaMeta()
	}

	// Compute output directory using Plex-compatible structure
	// Route to the correct base directory: movies/ for movies/TV, anime/ for anime
	var baseDir string
	if anime != nil && anime.IsMovieOrTV() {
		baseDir = util.DefaultMovieDownloadDir()
	} else {
		baseDir = util.DefaultDownloadDir()
	}
	var outputDir string
	if animeName != "" {
		// Intelligently organize: movies get flat paths, TV/anime get season paths
		if anime != nil && anime.IsMovie() {
			// Standalone movies: <baseDir>/<MovieName (Year) {ids}>/ (no season hierarchy)
			outputDir = util.FormatPlexMovieDir(baseDir, animeName, meta)
		} else {
			// TV shows and anime: <baseDir>/<Name (Year) {ids}>/Season XX/
			outputDir = util.FormatPlexEpisodeDir(baseDir, animeName, season, meta)
		}
	} else {
		// Fallback to URL-based directory for backward compatibility
		userHome, _ := os.UserHomeDir()
		safeAnimeName := strings.ReplaceAll(player.DownloadFolderFormatter(animeURL), " ", "_")
		outputDir = filepath.Join(userHome, ".local", "goanime", "downloads", "anime", safeAnimeName)
	}

	d := &EpisodeDownloader{
		config: DownloadConfig{
			AnimeURL:   animeURL,
			OutputDir:  outputDir,
			NumThreads: 4,
			Concurrent: 3,
			AnimeName:  util.SanitizeForFilename(animeName),
			Season:     season,
			Meta:       meta,
		},
		episodes: episodes,
		anime:    anime,
	}

	// Enrich with AniList metadata for per-episode season resolution
	if anime != nil && !anime.IsMovie() {
		enricher := metadata.NewEnricher()
		sm, _ := enricher.EnrichAnime(context.Background(), anime)
		d.seasonMap = sm
	}

	return d
}

// DownloadSingleEpisode downloads a specific episode by number
func (d *EpisodeDownloader) DownloadSingleEpisode(episodeNum int) error {
	episode, found := d.findEpisodeByNumber(episodeNum)
	if !found {
		return fmt.Errorf("episode %d not found", episodeNum)
	}

	// Create output directory
	outDir := d.episodeDir(episodeNum)
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	episodePath := filepath.Join(d.episodeDir(episodeNum), d.episodeFilename(episodeNum))

	// Check if episode already exists
	if d.fileExists(episodePath) {
		fmt.Printf("Episode %d already exists at: %s\n", episodeNum, episodePath)
		return d.promptPlayExisting(episodeNum, episodePath)
	}

	// Get video URL using enhanced method if possible, fallback to regular method
	videoURL, err := d.getBestQualityURL(episode.URL)
	if err != nil {
		return fmt.Errorf("failed to get video URL: %w", err)
	}

	// Download with progress
	return d.downloadWithProgress(videoURL, episodePath, episodeNum)
}

// DownloadEpisodeRange downloads a range of episodes
func (d *EpisodeDownloader) DownloadEpisodeRange(startEp, endEp int) error {
	if startEp > endEp {
		return fmt.Errorf("start episode (%d) cannot be greater than end episode (%d)", startEp, endEp)
	}

	episodesToDownload, existingEpisodes := d.partitionRange(startEp, endEp)
	// Handle case where all episodes already exist
	if len(episodesToDownload) == 0 {
		fmt.Printf("All episodes in range %d-%d already exist!\n", startEp, endEp)
		return d.promptPlayExistingRangeHuh(existingEpisodes)
	}
	fmt.Printf("Found %d episode(s) to download (episodes %d-%d)\n",
		len(episodesToDownload), startEp, endEp)
	// Download episodes concurrently with progress UI
	return d.downloadConcurrentWithProgress(episodesToDownload)
}

// DownloadAllEpisodes downloads every available episode from the episode list.
// Episodes that already exist on disk are skipped automatically.
func (d *EpisodeDownloader) DownloadAllEpisodes() error {
	if len(d.episodes) == 0 {
		return fmt.Errorf("no episodes available for download")
	}

	fmt.Printf("Found %d episode(s) total for download-all\n", len(d.episodes))

	episodesToDownload, existingCount := d.pendingEpisodes()

	if existingCount > 0 {
		fmt.Printf("Skipping %d already-downloaded episode(s)\n", existingCount)
	}

	if len(episodesToDownload) == 0 {
		fmt.Println("All episodes already downloaded!")
		return nil
	}

	fmt.Printf("Downloading %d episode(s)...\n", len(episodesToDownload))

	return d.downloadConcurrentWithProgress(episodesToDownload)
}

// downloadConcurrentWithProgress downloads multiple episodes with proper Bubble Tea progress UI
func (d *EpisodeDownloader) downloadConcurrentWithProgress(episodeNums []int) error {
	if len(episodeNums) == 0 {
		return nil
	}

	// Create progress model for overall progress
	m := newProgressModel(d.animeTitle(), fmt.Sprintf(tui.UIText("%d episodes", "%d episódios"), len(episodeNums)))

	// Calculate total bytes for all episodes
	var totalBytes int64
	episodeInfos := make(map[int]struct {
		videoURL string
		path     string
		size     int64
	})

	fmt.Println("Calculating download sizes...")
	var skippedEpisodes []int
	for _, epNum := range episodeNums {
		episode, found := d.findEpisodeByNumber(epNum)
		if !found {
			skippedEpisodes = append(skippedEpisodes, epNum)
			continue
		}

		videoURL, err := d.getBestQualityURL(episode.URL)
		if err != nil {
			util.Warnf("Failed to get video URL for episode %d: %v", epNum, err)
			skippedEpisodes = append(skippedEpisodes, epNum)
			continue
		}

		episodePath := filepath.Join(d.episodeDir(epNum), d.episodeFilename(epNum))

		// Get content length
		size, err := d.getContentLength(videoURL)
		if err != nil {
			util.Warnf("Failed to get content length for episode %d: %v", epNum, err)
			size = 100 * 1024 * 1024 // Default to 100MB estimate
		}

		episodeInfos[epNum] = struct {
			videoURL string
			path     string
			size     int64
		}{videoURL, episodePath, size}

		totalBytes += size
	}

	if len(skippedEpisodes) > 0 {
		fmt.Printf("Warning: %d episode(s) could not be resolved and will be skipped: %v\n", len(skippedEpisodes), skippedEpisodes)
	}

	if len(episodeInfos) == 0 {
		return fmt.Errorf("no episodes could be resolved for download (failed: %v)", skippedEpisodes)
	}

	m.totalBytes = totalBytes
	p := d.newSender(m)

	// Start downloads with progress tracking
	downloadComplete := make(chan error, 1)
	go func() {
		var err error
		defer func() {
			m.mu.Lock()
			m.done = true
			m.failed = err != nil
			m.mu.Unlock()
			d.sleepFn(500 * time.Millisecond)
			if err != nil {
				p.Send(statusMsg(tui.UIText("Some downloads failed", "Alguns downloads falharam")))
			} else {
				p.Send(statusMsg(tui.UIText("All downloads complete", "Todos os downloads foram concluídos")))
			}
			d.sleepFn(200 * time.Millisecond)
			p.Quit()
		}()

		err = d.downloadMultipleWithProgress(episodeNums, episodeInfos, m, p)
		downloadComplete <- err
	}()

	// Run progress bar
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("progress display error: %w", err)
	}

	// Wait for download completion
	if err := <-downloadComplete; err != nil {
		return err
	}

	fmt.Printf("\nAll %d episodes downloaded successfully!\n", len(episodeNums))
	if len(episodeNums) > 0 {
		epPath := filepath.Join(d.episodeDir(episodeNums[0]), d.episodeFilename(episodeNums[0]))
		printDownloadLocation(filepath.Dir(epPath))
	}
	return d.promptPlayDownloadedRangeHuh(episodeNums)
}

// downloadMultipleWithProgress performs concurrent downloads with progress updates
func (d *EpisodeDownloader) downloadMultipleWithProgress(episodeNums []int, episodeInfos map[int]struct {
	videoURL string
	path     string
	size     int64
}, progressModel *progressModel, program progressSender) error {
	var wg sync.WaitGroup
	sem := make(chan struct{}, d.config.Concurrent) // Limit concurrent downloads
	errChan := make(chan error, len(episodeNums))

	// Shared progress tracking
	var totalReceived int64
	var mu sync.Mutex

	for _, epNum := range episodeNums {
		info, exists := episodeInfos[epNum]
		if !exists {
			continue
		}

		wg.Add(1)
		go func(episodeNum int, info struct {
			videoURL string
			path     string
			size     int64
		}) {
			defer wg.Done()
			sem <- struct{}{}        // Acquire semaphore
			defer func() { <-sem }() // Release semaphore

			program.Send(statusMsg(fmt.Sprintf(tui.UIText("Downloading episode %d...", "Baixando episódio %d…"), episodeNum)))

			// Create a simple download progress tracker
			episodeReceived := int64(0)

			err := d.downloadEpisodeWithSharedProgress(info.videoURL, info.path, &episodeReceived, &totalReceived, &mu, progressModel, program)
			if err != nil {
				errChan <- fmt.Errorf("episode %d: download failed: %w", episodeNum, err)
				return
			}

			program.Send(statusMsg(fmt.Sprintf(tui.UIText("Episode %d completed!", "Episódio %d concluído!"), episodeNum)))
		}(epNum, info)
	}

	// Wait for all downloads to complete
	wg.Wait()
	close(errChan)

	// Check for errors
	var failures []error
	for err := range errChan {
		failures = append(failures, err)
	}

	if len(failures) > 0 {
		fmt.Println(tui.UIText("Some downloads failed:", "Alguns downloads falharam:"))
		for _, err := range failures {
			fmt.Printf("  - %v\n", err)
		}
		return fmt.Errorf(tui.UIText("%d download(s) failed", "Falha em %d download(s)"), len(failures))
	}

	return nil
}

// downloadEpisodeWithSharedProgress downloads an episode while updating shared progress
func (d *EpisodeDownloader) downloadEpisodeWithSharedProgress(videoURL, destPath string, episodeReceived, totalReceived *int64, mu *sync.Mutex, progressModel *progressModel, program progressSender) error {
	if strings.Contains(videoURL, "blogger.com") {
		return d.downloadWithYtDlp(videoURL, destPath)
	}

	// The shared client has no overall timeout: a video must download completely.
	resp, err := d.httpClient().Get(videoURL)
	if err != nil {
		return fmt.Errorf("failed to start download: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			util.Warnf("Failed to close response body: %v", closeErr)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	// Create destination file
	safeDest, err := d.sanitizeDestPath(destPath)
	if err != nil {
		return fmt.Errorf("invalid destination path: %w", err)
	}
	// #nosec G304: dest path validated by sanitizeDestPath to remain within configured OutputDir
	out, err := os.Create(safeDest)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer func() {
		if closeErr := out.Close(); closeErr != nil {
			util.Warnf("Failed to close output file: %v", closeErr)
		}
	}()

	// Copy with progress tracking
	buffer := make([]byte, 32*1024) // 32KB buffer

	for {
		n, err := resp.Body.Read(buffer)
		if n > 0 {
			// Write to file
			if _, writeErr := out.Write(buffer[:n]); writeErr != nil {
				return fmt.Errorf("failed to write to file: %w", writeErr)
			}

			// Update progress tracking
			mu.Lock()
			*episodeReceived += int64(n)
			*totalReceived += int64(n)

			// Update the progress model
			progressModel.mu.Lock()
			progressModel.received = *totalReceived
			progressModel.mu.Unlock()

			// Send progress update
			program.Send(progressMsg{
				received:   *totalReceived,
				totalBytes: progressModel.totalBytes,
			})
			mu.Unlock()
		}

		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read from response: %w", err)
		}
	}

	return nil
}

// Helper methods

func (d *EpisodeDownloader) findEpisodeByNumber(num int) (models.Episode, bool) {
	for _, ep := range d.episodes {
		if ep.Num == num {
			return ep, true
		}
	}
	return models.Episode{}, false
}

// printDownloadLocation prints the absolute path of the downloaded file/directory.
func printDownloadLocation(filePath string) {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		absPath = filePath
	}
	util.PrintSavedLocation("File saved at:", absPath)
}

func (d *EpisodeDownloader) fileExists(path string) bool {
	_, err := os.Stat(path)
	return !os.IsNotExist(err)
}

// sanitizeDestPath ensures the destination path stays within the configured OutputDir
func (d *EpisodeDownloader) sanitizeDestPath(p string) (string, error) {
	if p == "" {
		return "", fmt.Errorf("empty destination path")
	}
	cleaned := filepath.Clean(p)
	outDir := filepath.Clean(d.config.OutputDir)
	absDir, err := filepath.Abs(outDir)
	if err != nil {
		return "", err
	}
	absFile, err := filepath.Abs(cleaned)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absDir, absFile)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("destination escapes output directory: %s", cleaned)
	}
	return absFile, nil
}

// episodeFilename returns the filename for an episode using Plex-compatible naming
// when anime name is available, or falls back to simple numeric naming.
// For standalone movies, returns a flat filename without season/episode numbering.
func (d *EpisodeDownloader) episodeFilename(epNum int) string {
	if d.config.AnimeName != "" {
		// Check if this is a standalone movie — use flat naming
		if d.anime != nil && d.anime.IsMovie() {
			fileName := util.BuildMediaFileName(d.anime.Name, d.config.Meta)
			return fileName + ".mp4"
		}
		season, relEp := d.resolveEpisodeSeason(epNum)
		return util.PlexEpisodeFilename(d.config.AnimeName, season, relEp, d.config.Meta)
	}
	return fmt.Sprintf("%d.mp4", epNum)
}

// resolveEpisodeSeason returns the correct (season, relativeEp) for an absolute
// episode number using the AniList season map.
func (d *EpisodeDownloader) resolveEpisodeSeason(absEp int) (season, ep int) {
	if len(d.seasonMap) > 0 {
		for _, sm := range d.seasonMap {
			if absEp >= sm.StartEp && absEp <= sm.EndEp {
				return sm.Season, absEp - sm.StartEp + 1
			}
		}
		last := d.seasonMap[len(d.seasonMap)-1]
		return last.Season, absEp - last.StartEp + 1
	}
	return max(d.config.Season, 1), absEp
}

// episodeDir returns the output directory for an episode, using per-episode
// season resolution when a season map is available.
func (d *EpisodeDownloader) episodeDir(epNum int) string {
	if d.config.AnimeName == "" || (d.anime != nil && d.anime.IsMovie()) {
		return d.config.OutputDir
	}
	if len(d.seasonMap) > 0 {
		var baseDir string
		if d.anime != nil && d.anime.IsMovieOrTV() {
			baseDir = util.DefaultMovieDownloadDir()
		} else {
			baseDir = util.DefaultDownloadDir()
		}
		season, _ := d.resolveEpisodeSeason(epNum)
		return util.FormatPlexEpisodeDir(baseDir, d.config.AnimeName, season, d.config.Meta)
	}
	return d.config.OutputDir
}

func (d *EpisodeDownloader) getBestQualityURL(episodeURL string) (string, error) {
	// Use existing player functionality to get video URL
	return d.resolveVideoURL(episodeURL)
}

func (d *EpisodeDownloader) getContentLength(url string) (int64, error) {
	// Some CDNs answer without a Content-Length header; those need an estimate.
	// Based on ani-cli patterns
	opaque := isOpaqueStreamURL(url)

	// For streaming URLs that we know won't have Content-Length, return estimate immediately
	if strings.Contains(url, ".m3u8") || strings.Contains(url, "master.m3u8") {
		fmt.Println("HLS stream detected, using estimated size")
		return 400 * 1024 * 1024, nil // 400MB estimate for HLS streams
	}

	// Simple HTTP HEAD request to get content length
	httpClient := d.headClient()

	req, err := http.NewRequest("HEAD", url, http.NoBody)
	if err != nil {
		if opaque {
			fmt.Printf("HEAD request failed for opaque stream URL, using estimate: %v\n", err)
			return 300 * 1024 * 1024, nil // 300MB default for opaque streams
		}
		return 0, err
	}

	// Add a referer for hosts that require one.
	if opaque {
		req.Header.Set("Referer", "https://allmanga.to")
	}

	resp, err := httpClient.Do(req) // #nosec G704
	if err != nil {
		if opaque {
			fmt.Printf("HEAD request failed for opaque stream URL, using estimate: %v\n", err)
			return 300 * 1024 * 1024, nil // 300MB default for opaque streams
		}
		return 0, err
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			util.Warnf("Failed to close response body: %v", closeErr)
		}
	}()

	contentLength := resp.Header.Get("Content-Length")
	if contentLength == "" {
		// No Content-Length: fall back to an estimate.
		if opaque {
			fmt.Println("Content-Length header missing, using fallback estimate")
			return d.estimateStreamContentLength(url, httpClient)
		}
		return 0, fmt.Errorf("content-length header missing")
	}
	return strconv.ParseInt(contentLength, 10, 64)
}

// estimateStreamContentLength estimates the size of a stream whose server
// omits Content-Length.
func (d *EpisodeDownloader) estimateStreamContentLength(url string, client *http.Client) (int64, error) {
	// For streaming URLs (.m3u8), we can't get exact size, so return a reasonable estimate
	if strings.Contains(url, ".m3u8") {
		util.Debugf("HLS stream detected, using estimated size for download")
		// Return an estimated size for a typical episode (500MB)
		return 500 * 1024 * 1024, nil
	}

	// Otherwise ask for a byte range and read the size off the response.
	req, err := http.NewRequest("GET", url, http.NoBody)
	if err != nil {
		return 0, err
	}

	// Request only first few KB to check response
	req.Header.Set("Range", "bytes=0-4095")
	resp, err := client.Do(req) // #nosec G704
	if err != nil {
		// If range request fails, return default size
		util.Debugf("Range request failed, using default size estimate")
		return 300 * 1024 * 1024, nil // 300MB default
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			util.Warnf("Failed to close response body: %v", closeErr)
		}
	}()

	// Check Content-Range header for total size
	contentRange := resp.Header.Get("Content-Range")
	if contentRange != "" {
		// Parse "bytes 0-4095/12345678" format
		parts := strings.Split(contentRange, "/")
		if len(parts) == 2 && parts[1] != "*" {
			if totalSize, err := strconv.ParseInt(parts[1], 10, 64); err == nil {
				return totalSize, nil
			}
		}
	}

	// Fallback to default size estimate
	util.Debugf("Could not determine exact size, using default estimate")
	return 300 * 1024 * 1024, nil // 300MB default
}

// downloadWithProgress downloads a single episode with progress bar.
// Constructs the progress model + sender (TTY-bound by default), then
// delegates the actual pipeline to runDownloadWithProgress which is fully
// testable with an injected mock sender.
func (d *EpisodeDownloader) downloadWithProgress(videoURL, episodePath string, episodeNum int) error {
	if err := os.MkdirAll(filepath.Dir(episodePath), 0o700); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}
	m := newProgressModel(d.animeTitle(), fmt.Sprintf(tui.UIText("Episode %d", "Episódio %d"), episodeNum))

	contentLength, err := d.getContentLength(videoURL)
	if err != nil {
		fmt.Printf("Warning: Failed to get content length: %v, using fallback\n", err)
		contentLength = 200 * 1024 * 1024 // 200MB fallback
	}
	m.totalBytes = contentLength

	fmt.Printf("Download setup - Content Length: %d MB\n", contentLength/(1024*1024))

	return d.runDownloadWithProgress(videoURL, episodePath, episodeNum, m, d.newSender(m))
}

// runDownloadWithProgress executes the download pipeline against an arbitrary
// progressSender. Extracted from downloadWithProgress so tests can drive the
// full flow with a mock sender (no TTY) and verify the orchestration:
// goroutine launch, completion verification, file size checks, prompt call.
func (d *EpisodeDownloader) runDownloadWithProgress(videoURL, episodePath string, episodeNum int, m *progressModel, p progressSender) error {
	downloadComplete := make(chan error, 1)
	go func() {
		err := d.downloadEpisodeWithProgress(videoURL, episodePath, m, p)
		if err == nil && !d.fileExists(episodePath) {
			err = errors.New(tui.UIText("download failed: file was not created", "falha no download: o arquivo não foi criado"))
		}
		// The outcome goes into the model together with done, so the
		// frame drawn when the screen quits already says how it ended.
		status, linger := tui.UIText("Download complete", "Download concluído"), 1*time.Second
		if err != nil {
			status, linger = fmt.Sprintf(tui.UIText("Download failed: %v", "Falha no download: %v"), err), 500*time.Millisecond
		}
		m.mu.Lock()
		m.done = true
		m.failed = err != nil
		m.status = status
		m.mu.Unlock()
		p.Send(statusMsg(status))
		d.sleepFn(linger)
		p.Quit()
		downloadComplete <- err
	}()

	if _, err := p.Run(); err != nil {
		return fmt.Errorf("progress display error: %w", err)
	}
	if err := <-downloadComplete; err != nil {
		return err
	}
	if !d.fileExists(episodePath) {
		return fmt.Errorf("download verification failed: file does not exist")
	}
	if stat, err := os.Stat(episodePath); err == nil && stat.Size() < 1024 {
		return fmt.Errorf("download verification failed: file is too small (%d bytes)", stat.Size())
	}
	fmt.Printf("\nEpisode %d downloaded successfully!\n", episodeNum)
	printDownloadLocation(episodePath)
	return d.promptPlayDownloaded(episodeNum, episodePath)
}

// downloadMethod identifies which downloader backend handles a URL.
type downloadMethod int

const (
	methodHTTP downloadMethod = iota
	methodYtDlp
)

// selectDownloadMethod is the pure URL-routing rule used by
// downloadEpisodeWithProgress. Extracted so it can be tested exhaustively
// without invoking any actual download.
//
// Returns (primary, fallback, hasFallback). When hasFallback is true the
// caller must invoke fallback if primary errors.
func selectDownloadMethod(videoURL string) (primary, fallback downloadMethod, hasFallback bool) {
	switch {
	case strings.Contains(videoURL, ".m3u8") || strings.Contains(videoURL, "master.m3u8"):
		return methodYtDlp, methodHTTP, false
	case strings.Contains(videoURL, "wixmp.com") || strings.Contains(videoURL, "repackager.wixmp.com"):
		return methodYtDlp, methodHTTP, false
	case strings.Contains(videoURL, "blogger.com"):
		return methodYtDlp, methodHTTP, false
	case strings.Contains(videoURL, "sharepoint.com"):
		return methodHTTP, methodYtDlp, true
	case strings.Contains(videoURL, "allmanga"):
		return methodYtDlp, methodHTTP, false
	default:
		return methodHTTP, methodYtDlp, false
	}
}

// downloadEpisodeWithProgress downloads an episode with progress model and a
// progress sender (production: *tea.Program; tests: mock).
func (d *EpisodeDownloader) downloadEpisodeWithProgress(videoURL, destPath string, progressModel *progressModel, program progressSender) error {
	if videoURL == "" {
		return fmt.Errorf("empty video URL provided")
	}
	primary, fallback, hasFallback := selectDownloadMethod(videoURL)
	err := d.runMethod(primary, videoURL, destPath, progressModel, program)
	if err != nil && hasFallback {
		fmt.Printf("Primary download failed: %v, trying fallback\n", err)
		return d.runMethod(fallback, videoURL, destPath, progressModel, program)
	}
	return err
}

// runMethod dispatches to the actual download backend.
func (d *EpisodeDownloader) runMethod(m downloadMethod, videoURL, destPath string, pm *progressModel, program progressSender) error {
	switch m {
	case methodHTTP:
		return d.downloadHTTPWithProgress(videoURL, destPath, pm, program)
	case methodYtDlp:
		return d.downloadM3U8WithYtDlp(videoURL, destPath, pm, program)
	default:
		return fmt.Errorf("unknown download method: %d", m)
	}
}

// downloadHTTPWithProgress downloads via HTTP with progress tracking.
// HTTP client and progress sender are injectable via downloaderOptions.
func (d *EpisodeDownloader) downloadHTTPWithProgress(videoURL, destPath string, progressModel *progressModel, program progressSender) error {
	client := d.httpClient()

	resp, err := client.Get(videoURL)
	if err != nil {
		return fmt.Errorf("failed to start download: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			util.Warnf("Failed to close response body: %v", closeErr)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	// Ensure directory exists and validate destination path
	if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}
	safeDest, err := d.sanitizeDestPath(destPath)
	if err != nil {
		return fmt.Errorf("invalid destination path: %w", err)
	}
	// #nosec G304: dest path validated by sanitizeDestPath to remain within configured OutputDir
	out, err := os.Create(safeDest)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer func() {
		if closeErr := out.Close(); closeErr != nil {
			util.Warnf("Failed to close output file: %v", closeErr)
		}
	}()

	// Get actual content length from response if available
	actualContentLength := resp.ContentLength
	if actualContentLength > 0 {
		progressModel.mu.Lock()
		progressModel.totalBytes = actualContentLength
		progressModel.mu.Unlock()
	}

	// Copy with progress tracking
	buffer := make([]byte, 32*1024) // 32KB buffer
	var totalReceived int64

	for {
		n, err := resp.Body.Read(buffer)
		if n > 0 {
			// Write to file
			if _, writeErr := out.Write(buffer[:n]); writeErr != nil {
				return fmt.Errorf("failed to write to file: %w", writeErr)
			}

			// Update progress tracking
			totalReceived += int64(n)

			// Update the progress model
			progressModel.mu.Lock()
			progressModel.received = totalReceived
			// Update total bytes if we got it from response and it's more accurate
			if actualContentLength > 0 {
				progressModel.totalBytes = actualContentLength
			}
			progressModel.mu.Unlock()

			// Send progress update
			program.Send(progressMsg{
				received:   totalReceived,
				totalBytes: progressModel.totalBytes,
			})
		}

		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read from response: %w", err)
		}
	}

	// Send final progress update to ensure 100% is shown
	progressModel.mu.Lock()
	progressModel.received = totalReceived
	progressModel.mu.Unlock()

	program.Send(progressMsg{
		received:   totalReceived,
		totalBytes: progressModel.totalBytes,
	})

	fmt.Printf("HTTP download completed: %d bytes downloaded\n", totalReceived)
	return nil
}

// downloadM3U8WithYtDlp downloads m3u8/HLS streams using go-ytdlp library.
// Progress sender is injectable via downloaderOptions for testing.
func (d *EpisodeDownloader) downloadM3U8WithYtDlp(videoURL, destPath string, progressModel *progressModel, program progressSender) error {
	program.Send(statusMsg(tui.UIText("Starting yt-dlp download (using go-ytdlp library)...", "Iniciando download com yt-dlp…")))

	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Start a goroutine to simulate progress for yt-dlp downloads
	done := make(chan bool, 1)
	go func() {
		// Simulate progress updates since yt-dlp doesn't give us real-time progress easily
		for i := range 100 {
			select {
			case <-done:
				return
			default:
				time.Sleep(300 * time.Millisecond) // Update every 300ms

				// Simulate gradual progress
				simulatedReceived := int64(float64(progressModel.totalBytes) * float64(i) / 100.0)

				progressModel.mu.Lock()
				progressModel.received = simulatedReceived
				progressModel.mu.Unlock()

				program.Send(progressMsg{
					received:   simulatedReceived,
					totalBytes: progressModel.totalBytes,
				})

				if i%10 == 0 { // Update status every 3 seconds
					program.Send(statusMsg(fmt.Sprintf(tui.UIText("Downloading with yt-dlp... %d%%", "Baixando com yt-dlp… %d%%"), i)))
				}
			}
		}
	}()

	// Ensure yt-dlp is installed
	ctx := context.Background()
	if err := d.ensureYtDlp(ctx); err != nil {
		done <- true // Stop progress simulation
		return err
	}

	// Configure downloader using the basic API that we know works
	dl := ytdlp.New().
		Output(destPath) // -o destPath

	// Execute download
	_, err := dl.Run(ctx, videoURL)
	if err != nil {
		done <- true // Stop progress simulation
		return fmt.Errorf("go-ytdlp download failed: %w", err)
	}

	// Stop progress simulation
	done <- true

	// Verify the file was created
	if !d.fileExists(destPath) {
		// List files in directory to see what was created
		if dir := filepath.Dir(destPath); dir != "" {
			if files, err := os.ReadDir(dir); err == nil {
				util.Infof("Files in directory %s:", dir)
				for _, file := range files {
					util.Infof("  - %s", file.Name())
				}
			}
		}
		return fmt.Errorf("download failed: file was not created at %s", destPath)
	}

	// Check file size
	if stat, err := os.Stat(destPath); err == nil {
		if stat.Size() < 1024 {
			return fmt.Errorf("download failed: file is too small (%d bytes)", stat.Size())
		}
	}

	// Update progress to 100%
	progressModel.mu.Lock()
	progressModel.received = progressModel.totalBytes
	progressModel.mu.Unlock()

	program.Send(progressMsg{
		received:   progressModel.totalBytes,
		totalBytes: progressModel.totalBytes,
	})

	program.Send(statusMsg(tui.UIText("yt-dlp download completed successfully!", "Download com yt-dlp concluído!")))
	fmt.Printf("Download completed successfully: %s\n", destPath)

	return nil
}

func (d *EpisodeDownloader) downloadWithYtDlp(url, path string) error {
	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Use go-ytdlp library instead of command line
	ctx := context.Background()
	if err := d.ensureYtDlp(ctx); err != nil {
		return err
	}

	// Configure downloader
	dl := ytdlp.New().
		Output(path) // -o path

	fmt.Printf("Running go-ytdlp for: %s\n", url)

	// Execute download
	if _, err := dl.Run(ctx, url); err != nil {
		return fmt.Errorf("go-ytdlp error: %w", err)
	}

	// Verify the file was actually downloaded
	if !d.fileExists(path) {
		return fmt.Errorf("download failed: file was not created at %s", path)
	}

	return nil
}

// isUnsafeExtError returns true if yt-dlp rejected the URL due to an unusual file extension.
func isUnsafeExtError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "unsafe") && strings.Contains(s, "extension") ||
		strings.Contains(s, "unusual") && strings.Contains(s, "extension") ||
		strings.Contains(s, "is unusual and will be skipped")
}

func (d *EpisodeDownloader) promptPlayExisting(episodeNum int, episodePath string) error {
	fmt.Printf("Would you like to play episode %d? (y/n): ", episodeNum)
	var response string
	if _, err := d.scanln(&response); err != nil {
		util.Warnf("Failed to read input: %v", err)
		return nil
	}

	if isYes(response) {
		return d.playEpisode(episodePath, episodeNum)
	}
	return nil
}

func (d *EpisodeDownloader) promptPlayDownloaded(episodeNum int, episodePath string) error {
	fmt.Printf("Would you like to play the downloaded episode %d? (y/n): ", episodeNum)
	var response string
	if _, err := d.scanln(&response); err != nil {
		util.Warnf("Failed to read input: %v", err)
		return nil
	}

	if isYes(response) {
		return d.playEpisode(episodePath, episodeNum)
	}
	return nil
}

// promptPlayDownloadedRangeHuh shows a proper UI for episode selection using huh
func (d *EpisodeDownloader) promptPlayDownloadedRangeHuh(episodeNums []int) error {
	if len(episodeNums) == 0 {
		return nil
	}

	// For now, use a simple console prompt until we can properly import huh
	fmt.Printf("Which episode would you like to play? (")
	for i, epNum := range episodeNums {
		if i > 0 {
			fmt.Print(", ")
		}
		fmt.Printf("%d", epNum)
	}
	fmt.Print(", or 0 to exit): ")

	var choice int
	if _, err := d.scanln(&choice); err != nil {
		return fmt.Errorf("failed to read input: %w", err)
	}
	if choice == 0 {
		return nil
	}
	epNum, ok := episodeChoice(choice, episodeNums)
	if !ok {
		fmt.Printf("Episode %d not found in downloaded episodes.\n", choice)
		return nil
	}
	return d.playEpisode(filepath.Join(d.episodeDir(epNum), d.episodeFilename(epNum)), epNum)
}

// promptPlayExistingRangeHuh shows a proper UI for existing episode selection
func (d *EpisodeDownloader) promptPlayExistingRangeHuh(episodeNums []int) error {
	if len(episodeNums) == 0 {
		return nil
	}

	// For now, use a simple console prompt
	fmt.Printf("Which episode would you like to play? (1-%d, or 0 to exit): ", episodeNums[len(episodeNums)-1])

	var choice int
	if _, err := d.scanln(&choice); err != nil {
		return fmt.Errorf("failed to read input: %w", err)
	}
	if choice == 0 {
		return nil
	}
	epNum, ok := episodeChoice(choice, episodeNums)
	if !ok {
		fmt.Printf("Episode %d not found in downloaded episodes.\n", choice)
		return nil
	}
	return d.playEpisode(filepath.Join(d.episodeDir(epNum), d.episodeFilename(epNum)), epNum)
}

func (d *EpisodeDownloader) playEpisode(episodePath string, episodeNum int) error {
	fmt.Printf("Playing episode %d from: %s\n", episodeNum, episodePath)

	// Use StartVideo to play the local file with mpv
	socketPath, err := d.startVideo(episodePath, []string{})
	if err != nil {
		return fmt.Errorf("failed to start video: %w", err)
	}
	fmt.Printf("Started video playback for episode %d\n", episodeNum)
	fmt.Printf("MPV socket: %s\n", socketPath)
	return nil
}

// tickMsg represents a periodic update message
type tickMsg time.Time

// statusMsg represents a status update message
type statusMsg string

// progressMsg represents a progress update message
type progressMsg struct {
	received   int64
	totalBytes int64
}

// progressModel for tea progress display
type progressModel struct {
	progress   progress.Model
	totalBytes int64
	received   int64
	peakPct    float64 // highest progress percentage ever reached; ensures bar never goes backward
	status     string
	done       bool
	failed     bool // set with done when the download did not succeed
	mu         sync.Mutex

	// What the screen names and measures: the show, the episode or the
	// count of episodes, the terminal width, the speed and the start.
	title   string
	detail  string
	width   int
	rate    tui.RateMeter
	started time.Time
}

// newProgressModel is the progress screen of a download: title is the show,
// detail which part of it ("Episode 3", "12 episodes").
func newProgressModel(title, detail string) *progressModel {
	return &progressModel{progress: tui.NewTransferBar(), title: title, detail: detail, started: time.Now()}
}

// animeTitle is the show's name for the progress screen, "" when unknown.
func (d *EpisodeDownloader) animeTitle() string {
	if d.anime == nil {
		return ""
	}
	return d.anime.Name
}

// tickCmd returns a command that sends a tick message after a delay
func tickCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m *progressModel) Init() tea.Cmd {
	return tickCmd()
}

// monotonicPercent is the fraction the bar shows for received of total bytes.
// It never goes below peak (an estimate that shrinks must not pull the bar
// back) and never reaches 1 before the download is marked done, so the bar
// is not full while the file is still being finished. It returns the percent
// to show and the new peak.
func monotonicPercent(received, total int64, peak float64) (pct, newPeak float64) {
	if total > 0 && received > 0 {
		pct = float64(received) / float64(total)
	}
	if pct < peak {
		return peak, peak
	}
	if pct > 0 {
		pct = min(pct, 0.99)
		return pct, pct
	}
	return pct, peak
}

func (m *progressModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.done = true
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		m.mu.Lock()
		m.width = msg.Width
		m.progress.SetWidth(tui.TransferBarWidth(msg.Width))
		m.mu.Unlock()
		return m, nil
	case tickMsg:
		if m.done {
			return m, tea.Quit
		}
		m.mu.Lock()
		m.rate.Observe(m.received, time.Time(msg))
		var pct float64
		pct, m.peakPct = monotonicPercent(m.received, m.totalBytes, m.peakPct)
		if pct > 0 {
			cmd := m.progress.SetPercent(pct)
			m.mu.Unlock()
			return m, tea.Batch(cmd, tickCmd())
		}
		m.mu.Unlock()
		return m, tickCmd()
	case statusMsg:
		m.status = string(msg)
		return m, nil
	case progressMsg:
		m.mu.Lock()
		m.received = msg.received
		m.totalBytes = msg.totalBytes
		var pct float64
		pct, m.peakPct = monotonicPercent(m.received, m.totalBytes, m.peakPct)
		var cmd tea.Cmd
		if pct > 0 {
			cmd = m.progress.SetPercent(pct)
		}
		m.mu.Unlock()
		return m, cmd
	case progress.FrameMsg:
		var cmd tea.Cmd
		m.progress, cmd = m.progress.Update(msg)
		return m, cmd
	}
	return m, nil
}

// View renders the download in the GoAnime theme (tui.RenderTransfer).
func (m *progressModel) View() tea.View {
	m.mu.Lock()
	defer m.mu.Unlock()

	t := tui.Transfer{
		Label:   "Download",
		Gloss:   "ダウンロード",
		Title:   m.title,
		Detail:  m.detail,
		Bar:     m.progress.View(),
		Percent: m.peakPct,
		Stats:   tui.ByteStats(m.received, m.totalBytes, m.rate.Rate()),
		Status:  m.status,
	}
	switch {
	case m.done && m.failed:
		t.State = tui.TransferFailed
	case m.done:
		t.State = tui.TransferDone
		t.Bar, t.Percent = m.progress.ViewAs(1.0), 1
		t.Stats = tui.DoneStats(max(m.totalBytes, m.received), time.Since(m.started))
	}
	return tea.NewView(tui.RenderTransfer(&t, m.width))
}

// partitionRange splits startEp..endEp into the episodes still to download
// and those already on disk. Numbers the source does not have are skipped.
func (d *EpisodeDownloader) partitionRange(startEp, endEp int) (toDownload, existing []int) {
	for epNum := startEp; epNum <= endEp; epNum++ {
		if _, found := d.findEpisodeByNumber(epNum); !found {
			util.Warnf("Episode %d not found, skipping", epNum)
			continue
		}
		if d.fileExists(filepath.Join(d.episodeDir(epNum), d.episodeFilename(epNum))) {
			existing = append(existing, epNum)
		} else {
			toDownload = append(toDownload, epNum)
		}
	}
	return toDownload, existing
}

// pendingEpisodes lists the episodes of the whole show that are not on disk
// yet, and counts those that are. An episode's number is its Num, else its
// Number text; one with neither is left out.
func (d *EpisodeDownloader) pendingEpisodes() (toDownload []int, existingCount int) {
	for _, ep := range d.episodes {
		epNum := ep.Num
		if epNum <= 0 {
			n, err := strconv.Atoi(ep.Number)
			if err != nil || n <= 0 {
				continue
			}
			epNum = n
		}
		if d.fileExists(filepath.Join(d.episodeDir(epNum), d.episodeFilename(epNum))) {
			existingCount++
		} else {
			toDownload = append(toDownload, epNum)
		}
	}
	return toDownload, existingCount
}

// isYes reports whether a typed answer means yes.
func isYes(response string) bool {
	return strings.EqualFold(response, "y") || strings.EqualFold(response, "yes")
}

// episodeChoice resolves a typed number against the listed episodes; 0 and
// numbers not in the list resolve to nothing.
func episodeChoice(choice int, episodeNums []int) (int, bool) {
	if choice == 0 {
		return 0, false
	}
	for _, n := range episodeNums {
		if n == choice {
			return n, true
		}
	}
	return 0, false
}

// isOpaqueStreamURL reports whether the host serves streams that usually
// carry no Content-Length, so the size has to be estimated.
func isOpaqueStreamURL(url string) bool {
	for _, host := range []string{"sharepoint.com", "wixmp.com", ".m3u8", "blogger.com"} {
		if strings.Contains(url, host) {
			return true
		}
	}
	return false
}

// headClient is the client for the size probe: short timeouts, since a slow
// HEAD must fall back to an estimate rather than stall the batch.
func (d *EpisodeDownloader) headClient() *http.Client {
	if d.opts.httpClient != nil {
		return d.opts.httpClient
	}
	return &http.Client{
		Transport: api.SafeTransport(10 * time.Second),
		Timeout:   10 * time.Second,
	}
}
