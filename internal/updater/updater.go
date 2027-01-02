package updater

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/alvarorichard/Goanime/v2/internal/tui"
	"github.com/alvarorichard/Goanime/v2/internal/util"
	"github.com/alvarorichard/Goanime/v2/internal/util/jsonx"
	"github.com/alvarorichard/Goanime/v2/internal/version"
)

// maxJSONResponseBytes caps how much of an HTTP response jsonx.Decode will read
// before failing with jsonx.ErrTooLarge. The decoders this replaced
// (json.NewDecoder(resp.Body)) had no bound at all, so a hostile or broken
// upstream could stream until the process ran out of memory.
const maxJSONResponseBytes = 10 << 20 // 10 MiB

// checksumsAssetName is the file every release publishes with the SHA-256
// digest of each of its assets, in sha256sum format.
const checksumsAssetName = "checksums-sha256.txt"

// maxChecksumsBytes caps how much of the checksums file is read. The real file
// is under 1 KiB; anything near this size is not a checksums file.
const maxChecksumsBytes = 1 << 20 // 1 MiB

// maxUpdateBytes caps both the downloaded asset and the extracted executable.
// A release binary is far smaller; this only stops a broken or hostile server
// from filling the disk. Anything over the cap is rejected, never truncated.
// It is a variable only so tests can lower it without allocating 512 MiB.
var maxUpdateBytes int64 = 512 << 20 // 512 MiB

const (
	// maxRedirects is the redirect limit for release downloads, matching the
	// standard library's default while allowing every hop to be revalidated.
	maxRedirects = 10

	// updateProbeTimeout bounds the pre-install check that runs the downloaded
	// executable with --version.
	updateProbeTimeout = 30 * time.Second
)

// Suffixes of the files the updater keeps next to the running executable.
// They are all replaced or removed before the update finishes, except for the
// backup, which survives until the new binary has started successfully.
const (
	updateBackupSuffix = ".backup"
	updateStagedSuffix = ".new"
	updateMarkerSuffix = ".update-pending"
	updateScriptSuffix = ".update.bat"
)

const (
	GitHubOwner = "alvarorichard"
	GitHubRepo  = "GoAnime"
	GitHubAPI   = "https://api.github.com/repos/" + GitHubOwner + "/" + GitHubRepo
)

// errUpdateDeferred means the replacement was handed to a helper process and
// will only happen after this process exits. It is not a failure and must not
// trigger a rollback: rolling back while the helper waits would overwrite the
// new binary as soon as the process ends.
var errUpdateDeferred = errors.New("update deferred until restart")

// ErrUpdateInProgress is returned when another GoAnime process is already
// updating or rolling back this executable. Two concurrent replacements could
// overwrite each other's backup and leave no working binary behind.
var ErrUpdateInProgress = errors.New("another update or rollback is already in progress")

// Injectable hooks (overridden by tests).
var (
	releaseAPIURL          = GitHubAPI + "/releases/latest"
	findAssetFn            = findAssetForPlatform
	downloadFn             = downloadAsset
	fetchChecksumsFn       = fetchChecksums
	verifyDownloadFn       = verifyDownload
	verifyUpdateBinaryFn   = verifyUpdateBinary
	osExecutableFn         = os.Executable
	replaceExecutableFn    = replaceExecutable
	runForm                = tui.RunClean
	downloadRequestTimeout = 10 * time.Minute
)

// GitHubRelease represents a GitHub release
type GitHubRelease struct {
	TagName string `json:"tag_name"`
	Name    string `json:"name"`
	Body    string `json:"body"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// CheckForUpdates checks if a new version is available on GitHub
func CheckForUpdates() (*GitHubRelease, bool, error) {
	return checkForUpdatesFromURL(releaseAPIURL, version.Version)
}

// checkForUpdatesFromURL is the internal implementation that accepts a custom
// API URL and current version string. This enables testing the full update
// check flow with a mock HTTP server.
func checkForUpdatesFromURL(apiURL, currentVer string) (*GitHubRelease, bool, error) {
	// Get latest release from GitHub API
	httpClient := &http.Client{Timeout: 60 * time.Second}
	resp, err := httpClient.Get(apiURL) // #nosec G107 -- URL is validated by caller or is a constant trusted GitHub API endpoint
	if err != nil {
		return nil, false, fmt.Errorf("failed to fetch latest release: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			util.Debug("Failed to close response body:", closeErr)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("GitHub API returned status %d", resp.StatusCode)
	}

	var release GitHubRelease
	if err := jsonx.Decode(resp.Body, maxJSONResponseBytes, &release); err != nil {
		return nil, false, fmt.Errorf("failed to decode release data: %w", err)
	}

	// Compare versions - strip "v" prefix from both to normalize
	currentVersion := strings.TrimPrefix(currentVer, "v")
	latestVersion := strings.TrimPrefix(release.TagName, "v")

	isNewer, err := isVersionNewer(latestVersion, currentVersion)
	if err != nil {
		return nil, false, fmt.Errorf("failed to compare versions: %w", err)
	}

	return &release, isNewer, nil
}

// PerformUpdate downloads and installs the latest version
func PerformUpdate(release *GitHubRelease) error {
	// Find the appropriate asset for current platform
	assetURL, assetName, err := findAssetFn(release)
	if err != nil {
		return err
	}

	// Get current executable path and hold the per-executable update lock for
	// the whole download and replacement, so two updates cannot race on the
	// backup, staged file and marker.
	currentExe, err := osExecutableFn()
	if err != nil {
		return fmt.Errorf("failed to get current executable path: %w", err)
	}
	lock, err := acquireUpdateLock(currentExe)
	if err != nil {
		return err
	}
	defer lock.release()

	util.Infof("Downloading update: %s", assetName)

	// Download the asset
	tempFile, err := downloadFn(assetURL, assetName)
	if err != nil {
		return fmt.Errorf("failed to download update: %w", err)
	}
	defer func() {
		if removeErr := os.Remove(tempFile); removeErr != nil {
			util.Debug("Failed to remove temp file:", removeErr)
		}
	}()

	// Verify before anything else touches the file, including zip extraction:
	// nothing from an unverified download may reach the executable's path.
	util.Info("Verifying the download against " + checksumsAssetName + "...")
	if err := verifyDownloadFn(release, tempFile, assetName); err != nil {
		return fmt.Errorf("update verification failed, nothing was installed: %w", err)
	}
	util.Info("Checksum verified")

	updateFile := tempFile
	cleanupUpdateFile := func() {}

	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(assetName), ".zip") {
		util.Info("Extracting executable from Windows zip package...")

		extractedExe, cleanup, extractErr := extractExecutableFromZipAsset(tempFile)
		if extractErr != nil {
			return fmt.Errorf("failed to extract executable from update package: %w", extractErr)
		}

		updateFile = extractedExe
		cleanupUpdateFile = cleanup
	}
	defer cleanupUpdateFile()

	// Prove the verified binary actually starts before touching the installed
	// copy. A corrupt, wrong-architecture or broken release is rejected here,
	// while the current executable and its backup are still untouched.
	util.Info("Checking the downloaded executable...")
	if err := verifyUpdateBinaryFn(updateFile); err != nil {
		return fmt.Errorf("downloaded update failed verification, nothing was installed: %w", err)
	}

	// Hash the update now. On Windows the helper uses the same digest to
	// verify the staged copy and the installed file; the marker left behind
	// lets the next start prove that this executable is the one we installed.
	newHash, err := fileSHA256(updateFile)
	if err != nil {
		return fmt.Errorf("failed to hash update: %w", err)
	}

	// Create a backup of the current executable. It is deliberately not
	// removed on success: CleanupAfterUpdate deletes it only after the new
	// binary has actually started, so a crash on startup still leaves a
	// working copy next to the executable.
	backupFile := updateBackupPath(currentExe)
	if err := copyFile(currentExe, backupFile); err != nil {
		return fmt.Errorf("failed to create backup: %w", err)
	}

	// Replace current executable
	if err := replaceExecutableFn(currentExe, updateFile); err != nil {
		// The Windows helper will finish after this process exits. Rolling
		// back here would overwrite the staged file as soon as we terminated.
		if errors.Is(err, errUpdateDeferred) {
			util.Info("Update will complete when you restart the application")
			return nil
		}

		// Try to restore the backup if replacement fails. If the restore
		// itself fails, keep the backup: it is the only working copy left.
		if _, backupErr := os.Stat(backupFile); backupErr == nil {
			if restoreErr := copyFile(backupFile, currentExe); restoreErr != nil {
				util.Warn("Failed to restore backup; it was kept at", backupFile+":", restoreErr)
			} else {
				util.Info("Successfully restored backup after failed update")
				if removeErr := os.Remove(backupFile); removeErr != nil {
					util.Debug("Failed to remove backup after restore:", removeErr)
				}
			}
		}

		return fmt.Errorf("failed to replace executable: %w", err)
	}

	// Replacement is in place. Record its digest so the next start can clean
	// up the backup and staged files, and prove the installed binary runs.
	if err := writeUpdateMarker(currentExe, newHash); err != nil {
		util.Warn("Update installed, but the post-update marker could not be written:", err)
	}

	util.Info("Update completed successfully! Please restart the application.")
	return nil
}

// extractedExecutableName is what the executable of a zip asset is saved as.
const extractedExecutableName = "goanime.exe"

func extractExecutableFromZipAsset(zipPath string) (executablePath string, cleanup func(), err error) {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", nil, fmt.Errorf("failed to open zip file: %w", err)
	}
	defer func() {
		if closeErr := reader.Close(); closeErr != nil {
			util.Debug("Failed to close zip reader:", closeErr)
		}
	}()

	isPortableExe := func(name string) bool {
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".exe") {
			return false
		}
		if strings.Contains(lower, "installer") {
			return false
		}
		return strings.HasPrefix(lower, "goanime")
	}

	isFallbackExe := func(name string) bool {
		lower := strings.ToLower(name)
		return strings.HasSuffix(lower, ".exe") && !strings.Contains(lower, "installer")
	}

	var selected *zip.File
	for _, f := range reader.File {
		if f.FileInfo().IsDir() {
			continue
		}

		entryName := filepath.Base(f.Name)
		if isPortableExe(entryName) {
			selected = f
			break
		}
	}

	if selected == nil {
		for _, f := range reader.File {
			if f.FileInfo().IsDir() {
				continue
			}

			entryName := filepath.Base(f.Name)
			if isFallbackExe(entryName) {
				selected = f
				break
			}
		}
	}

	if selected == nil {
		return "", nil, fmt.Errorf("no portable executable found in zip asset")
	}

	// Reject an oversized entry from its header before creating anything. The
	// header can lie, so the copy below also enforces the cap and rejects any
	// overflow instead of silently truncating the executable.
	// #nosec G115 -- maxUpdateBytes is a positive cap (512 MiB; tests only lower it).
	if selected.UncompressedSize64 > uint64(maxUpdateBytes) {
		return "", nil, fmt.Errorf("executable %q in zip is too large: %d bytes exceeds the %d byte limit",
			selected.Name, selected.UncompressedSize64, maxUpdateBytes)
	}

	tempDir, err := os.MkdirTemp("", "goanime-update-extract-")
	if err != nil {
		return "", nil, fmt.Errorf("failed to create extraction directory: %w", err)
	}

	cleanup = func() {
		if removeErr := os.RemoveAll(tempDir); removeErr != nil {
			util.Debug("Failed to remove extraction directory:", removeErr)
		}
	}

	entryReader, err := selected.Open()
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("failed to open executable entry: %w", err)
	}
	defer func() {
		if closeErr := entryReader.Close(); closeErr != nil {
			util.Debug("Failed to close zip entry reader:", closeErr)
		}
	}()

	// The entry's own name never reaches the filesystem: it comes from the
	// archive, and the updater only needs the bytes.
	root, err := os.OpenRoot(tempDir)
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("failed to open extraction root: %w", err)
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil {
			util.Debug("Failed to close extraction root:", closeErr)
		}
	}()

	outFile, err := root.Create(extractedExecutableName)
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("failed to create extracted executable: %w", err)
	}

	// Read at most one byte over the limit: anything beyond it is an
	// oversized archive entry and must be rejected, never truncated.
	written, copyErr := io.CopyN(outFile, entryReader, maxUpdateBytes+1)
	if copyErr != nil && !errors.Is(copyErr, io.EOF) {
		if closeErr := outFile.Close(); closeErr != nil {
			util.Debug("Failed to close extracted executable after copy error:", closeErr)
		}
		cleanup()
		return "", nil, fmt.Errorf("failed to extract executable: %w", copyErr)
	}
	if written > maxUpdateBytes {
		if closeErr := outFile.Close(); closeErr != nil {
			util.Debug("Failed to close oversized extracted executable:", closeErr)
		}
		cleanup()
		return "", nil, fmt.Errorf("executable %q in zip exceeds the %d byte limit", selected.Name, maxUpdateBytes)
	}

	extractedPath := filepath.Join(tempDir, extractedExecutableName)

	if closeErr := outFile.Close(); closeErr != nil {
		cleanup()
		return "", nil, fmt.Errorf("failed to close extracted executable: %w", closeErr)
	}

	return extractedPath, cleanup, nil
}

// PromptForUpdate shows an interactive prompt asking user if they want to update
func PromptForUpdate(release *GitHubRelease) (bool, error) {
	var shouldUpdate bool

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewNote().
				Title(tui.UIText("Update Available", "Atualização disponível")).
				Description(fmt.Sprintf(tui.UIText("A new version of GoAnime is available!\n\nCurrent version: %s\nLatest version: %s\n\nRelease notes:\n%s",
					"Uma nova versão do GoAnime está disponível!\n\nVersão atual: %s\nVersão disponível: %s\n\nNotas da versão:\n%s"),
					version.Version,
					release.TagName,
					truncateText(release.Body, 300))),

			huh.NewConfirm().
				Title(tui.UIText("Would you like to update now?", "Deseja atualizar agora?")).
				Affirmative(tui.UIText("Yes", "Sim")).
				Negative(tui.UIText("No", "Não")).
				Value(&shouldUpdate),
		),
	)

	if err := runForm(form.WithTheme(tui.FormTheme()).WithKeyMap(tui.FormKeyMap()).Run); err != nil {
		return false, fmt.Errorf("failed to show update prompt: %w", err)
	}

	return shouldUpdate, nil
}

// CheckAndPromptUpdate is a convenience function that checks for updates and prompts user
func CheckAndPromptUpdate() error {
	release, hasUpdate, err := CheckForUpdates()
	if err != nil {
		return fmt.Errorf("failed to check for updates: %w", err)
	}

	if !hasUpdate {
		util.Info("You are running the latest version!")
		return nil
	}

	shouldUpdate, err := PromptForUpdate(release)
	if err != nil {
		return err
	}

	if shouldUpdate {
		return PerformUpdate(release)
	}

	util.Info("Update cancelled by user")
	return nil
}

// CheckForUpdatesQuietly checks for updates without user interaction
func CheckForUpdatesQuietly() {
	release, hasUpdate, err := CheckForUpdates()
	if err != nil {
		util.Debug("Failed to check for updates:", err)
		return
	}

	if hasUpdate {
		util.Info(fmt.Sprintf("New version available: %s (current: %s)",
			release.TagName, version.Version))
		util.Info("Run with --update flag to update")
	}
}

// Helper functions

type parsedVersion struct {
	core       []uint64
	prerelease []string
}

func isVersionNewer(latest, current string) (bool, error) {
	latestVersion, err := parseVersion(latest)
	if err != nil {
		return false, fmt.Errorf("invalid version format in latest: %s: %w", latest, err)
	}
	currentVersion, err := parseVersion(current)
	if err != nil {
		return false, fmt.Errorf("invalid version format in current: %s: %w", current, err)
	}
	return compareParsedVersions(latestVersion, currentVersion) > 0, nil
}

// parseVersion accepts SemVer 2.0 versions plus the lenient forms GoAnime has
// historically used: an optional leading "v", fewer than three numeric core
// parts (1.8 means 1.8.0), or extra numeric core parts (1.2.3.4). Build
// metadata is validated and discarded. Pre-release identifiers use SemVer's
// precedence rules.
func parseVersion(raw string) (parsedVersion, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "v")
	if raw == "" {
		return parsedVersion{}, fmt.Errorf("version is empty")
	}

	if core, build, hasBuild := strings.Cut(raw, "+"); hasBuild {
		if core == "" || build == "" {
			return parsedVersion{}, fmt.Errorf("invalid build metadata")
		}
		for _, id := range strings.Split(build, ".") {
			if !isVersionIdentifier(id) {
				return parsedVersion{}, fmt.Errorf("invalid build metadata %q", build)
			}
		}
		raw = core
	}

	var prerelease []string
	if core, pre, hasPre := strings.Cut(raw, "-"); hasPre {
		if core == "" || pre == "" {
			return parsedVersion{}, fmt.Errorf("invalid pre-release")
		}
		prerelease = strings.Split(pre, ".")
		for _, id := range prerelease {
			if !isVersionIdentifier(id) {
				return parsedVersion{}, fmt.Errorf("invalid pre-release %q", pre)
			}
		}
		raw = core
	}

	if raw == "" {
		return parsedVersion{}, fmt.Errorf("version is empty")
	}
	parts := strings.Split(raw, ".")
	core := make([]uint64, len(parts))
	for i, part := range parts {
		if part == "" || !isNumericIdentifier(part) {
			return parsedVersion{}, fmt.Errorf("invalid numeric component %q", part)
		}
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return parsedVersion{}, fmt.Errorf("invalid numeric component %q: %w", part, err)
		}
		core[i] = n
	}
	return parsedVersion{core: core, prerelease: prerelease}, nil
}

func isVersionIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && r != '-' {
			return false
		}
	}
	return true
}

func isNumericIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func compareParsedVersions(a, b parsedVersion) int {
	coreLen := max(len(a.core), len(b.core))
	for i := range coreLen {
		var av, bv uint64
		if i < len(a.core) {
			av = a.core[i]
		}
		if i < len(b.core) {
			bv = b.core[i]
		}
		if av > bv {
			return 1
		}
		if av < bv {
			return -1
		}
	}

	// A pre-release is older than the normal release with the same core.
	if len(a.prerelease) == 0 && len(b.prerelease) == 0 {
		return 0
	}
	if len(a.prerelease) == 0 {
		return 1
	}
	if len(b.prerelease) == 0 {
		return -1
	}

	shared := min(len(a.prerelease), len(b.prerelease))
	for i := range shared {
		if c := comparePrereleaseIdentifier(a.prerelease[i], b.prerelease[i]); c != 0 {
			return c
		}
	}
	switch {
	case len(a.prerelease) > len(b.prerelease):
		return 1
	case len(a.prerelease) < len(b.prerelease):
		return -1
	default:
		return 0
	}
}

func comparePrereleaseIdentifier(a, b string) int {
	aNumeric, bNumeric := isNumericIdentifier(a), isNumericIdentifier(b)
	switch {
	case aNumeric && bNumeric:
		return compareNumericStrings(a, b)
	case aNumeric:
		return -1 // Numeric identifiers have lower precedence.
	case bNumeric:
		return 1
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareNumericStrings(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if a == "" {
		a = "0"
	}
	if b == "" {
		b = "0"
	}
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// PlatformInfo holds platform-specific information
type PlatformInfo struct {
	OS   string
	Arch string
}

// GetCurrentPlatform returns the current platform information
func GetCurrentPlatform() PlatformInfo {
	return PlatformInfo{
		OS:   runtime.GOOS,
		Arch: runtime.GOARCH,
	}
}

func findAssetForPlatform(release *GitHubRelease) (downloadURL, filename string, err error) {
	return findAssetForPlatformWithInfo(release, GetCurrentPlatform())
}

func findAssetForPlatformWithInfo(release *GitHubRelease, platform PlatformInfo) (downloadURL, filename string, err error) {
	// Log available assets for debugging
	util.Debug("Looking for assets for platform:", platform.OS+"/"+platform.Arch)
	util.Debug("Available assets in release:")
	for _, asset := range release.Assets {
		util.Debug("  -", asset.Name)
	}

	// Map platform names to expected asset names
	var expectedNames []string
	switch platform.OS {
	case "windows":
		expectedNames = []string{
			fmt.Sprintf("goanime-windows-%s.exe", platform.Arch),
			fmt.Sprintf("goanime-windows-%s.zip", platform.Arch), // Also check zip files
			"goanime-windows.exe",
			"goanime.exe",
		}
	case "darwin":
		expectedNames = []string{
			fmt.Sprintf("goanime-darwin-%s", platform.Arch),
			fmt.Sprintf("goanime-macos-%s", platform.Arch),
			"goanime-darwin-universal", // Universal binary (explicit)
			"goanime-darwin",           // Universal binary (generic) or fallback
			"goanime-macos",            // Alternative generic name
		}
	case "linux":
		expectedNames = []string{
			fmt.Sprintf("goanime-linux-%s", platform.Arch),
			"goanime-linux",
			"goanime",
		}
	default:
		return "", "", fmt.Errorf("unsupported platform: %s", platform.OS)
	}

	util.Debug("Looking for expected names:", strings.Join(expectedNames, ", "))

	// Find matching asset
	for _, asset := range release.Assets {
		for _, expectedName := range expectedNames {
			if strings.EqualFold(asset.Name, expectedName) {
				util.Debug("Found matching asset:", asset.Name)
				return asset.BrowserDownloadURL, asset.Name, nil
			}
		}
	}

	return "", "", fmt.Errorf("no compatible asset found for %s/%s", platform.OS, platform.Arch)
}

// validateGitHubURLWithTestFlag validates URLs with optional test mode support
func validateGitHubURLWithTestFlag(urlStr string, allowTestMode bool) error {
	parsedURL, err := neturl.Parse(urlStr)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if parsedURL.Host == "" {
		return fmt.Errorf("URL has no host")
	}
	if parsedURL.User != nil {
		return fmt.Errorf("URL must not contain credentials")
	}
	if parsedURL.Scheme != "https" && parsedURL.Scheme != "http" {
		return fmt.Errorf("unsupported URL scheme %q", parsedURL.Scheme)
	}

	// Allow only loopback HTTP servers when a test explicitly enables them.
	if allowTestMode && isLoopbackHost(parsedURL.Hostname()) {
		return nil
	}

	// Only allow GitHub domains.
	allowedHosts := []string{
		"github.com",
		"api.github.com",
		"objects.githubusercontent.com",
		"release-assets.githubusercontent.com",
		"github-releases.githubusercontent.com",
	}

	host := strings.ToLower(parsedURL.Hostname())
	if !slices.Contains(allowedHosts, host) || parsedURL.Port() != "" {
		return fmt.Errorf("URL host %s not allowed", parsedURL.Host)
	}

	// Ensure HTTPS outside test mode.
	if parsedURL.Scheme != "https" {
		return fmt.Errorf("only HTTPS URLs are allowed")
	}

	return nil
}

func isLoopbackHost(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

// newUpdateHTTPClient builds an HTTP client with a hard timeout and redirect
// validation for every hop. Following a redirect without revalidating it would
// let a compromised or misconfigured URL send the updater to any host.
func newUpdateHTTPClient(timeout time.Duration, allowTestMode bool) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("too many redirects (maximum %d)", maxRedirects)
			}
			if err := validateGitHubURLWithTestFlag(req.URL.String(), allowTestMode); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			return nil
		},
	}
}

// validateFilePath validates that a file path is safe and doesn't contain directory traversal
func validateFilePath(path string) error {
	// Clean the path to resolve any .. or . components
	cleanPath := filepath.Clean(path)

	// Check for directory traversal attempts
	if strings.Contains(cleanPath, "..") {
		return fmt.Errorf("path contains directory traversal: %s", path)
	}

	// Ensure the path is absolute or within expected directories
	if !filepath.IsAbs(cleanPath) {
		// For relative paths, ensure they don't start with ..
		if strings.HasPrefix(cleanPath, "..") {
			return fmt.Errorf("relative path traversal detected: %s", path)
		}
	}

	return nil
}

// createSafeTempFile creates a new unique temp file with 0600 permissions.
// os.CreateTemp uses O_EXCL, so a pre-created file or symlink at a predictable
// path can never be followed or overwritten.
func createSafeTempFile(filename string) (*os.File, string, error) {
	filename = filepath.Base(filename)
	if filename == "" || filename == "." || filename == ".." || filename == string(filepath.Separator) {
		return nil, "", fmt.Errorf("invalid filename: %q", filename)
	}

	pattern := "goanime-update-" + filename + "-*"
	if len(pattern) > 200 {
		pattern = "goanime-update-*"
	}
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return nil, "", err
	}
	name := f.Name()
	return f, name, nil
}

func downloadAsset(url, filename string) (string, error) {
	return downloadAssetWithTestFlag(url, filename, false)
}

// downloadAssetWithTestFlag downloads an asset with optional test mode support
func downloadAssetWithTestFlag(rawURL, filename string, allowTestMode bool) (string, error) {
	// Validate URL before making request
	if err := validateGitHubURLWithTestFlag(rawURL, allowTestMode); err != nil {
		return "", fmt.Errorf("URL validation failed: %w", err)
	}

	client := newUpdateHTTPClient(downloadRequestTimeout, allowTestMode)
	// #nosec G107 - URL is validated above to ensure it's from trusted GitHub domains
	resp, err := client.Get(rawURL)
	if err != nil {
		return "", err
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			util.Debug("Failed to close response body:", closeErr)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed with status %d", resp.StatusCode)
	}
	if resp.ContentLength > maxUpdateBytes {
		return "", fmt.Errorf("download is too large: %d bytes exceeds the %d byte limit",
			resp.ContentLength, maxUpdateBytes)
	}

	out, tempFile, err := createSafeTempFile(filename)
	if err != nil {
		return "", fmt.Errorf("failed to create safe temp file: %w", err)
	}
	success := false
	defer func() {
		if success {
			return
		}
		if closeErr := out.Close(); closeErr != nil {
			util.Debug("Failed to close temp file after error:", closeErr)
		}
		if removeErr := os.Remove(tempFile); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			util.Debug("Failed to remove temp file after error:", removeErr)
		}
	}()

	// Copy with progress indication, stopping one byte past the cap so an
	// oversized or endless response is rejected rather than truncated.
	util.Info("Downloading...")
	written, err := io.Copy(out, io.LimitReader(resp.Body, maxUpdateBytes+1))
	if err != nil {
		return "", err
	}
	if written > maxUpdateBytes {
		return "", fmt.Errorf("download exceeds the %d byte limit", maxUpdateBytes)
	}
	if err := out.Sync(); err != nil {
		return "", fmt.Errorf("failed to flush downloaded file: %w", err)
	}
	if err := out.Close(); err != nil {
		return "", fmt.Errorf("failed to close downloaded file: %w", err)
	}
	success = true
	return tempFile, nil
}

// verifyDownload checks a downloaded release asset against the release's
// checksums-sha256.txt. A release that does not publish the file, or a file
// with no entry for the asset, is refused: installing an unverified executable
// is never the fallback.
func verifyDownload(release *GitHubRelease, path, assetName string) error {
	url, err := findAssetURL(release, checksumsAssetName)
	if err != nil {
		return err
	}
	sigURL, err := findAssetURL(release, checksumsSignatureAssetName)
	if err != nil {
		return err
	}

	data, err := fetchChecksumsFn(url)
	if err != nil {
		return fmt.Errorf("failed to download %s: %w", checksumsAssetName, err)
	}
	sig, err := fetchChecksumsFn(sigURL)
	if err != nil {
		return fmt.Errorf("failed to download %s: %w", checksumsSignatureAssetName, err)
	}

	// The manifest is only read once the maintainer's signature on it holds:
	// the checksums come from the same release as the asset, so on their own
	// they prove integrity, not origin.
	if err := verifyMinisign(data, sig, trustedPublicKeys); err != nil {
		return fmt.Errorf("%s signature check failed: %w", checksumsAssetName, err)
	}

	sums, err := parseChecksums(data)
	if err != nil {
		return err
	}

	return verifyAssetChecksum(path, assetName, sums)
}

// findAssetURL returns the download URL of the release asset called name.
func findAssetURL(release *GitHubRelease, name string) (string, error) {
	for _, asset := range release.Assets {
		if strings.EqualFold(asset.Name, name) {
			return asset.BrowserDownloadURL, nil
		}
	}
	return "", fmt.Errorf("release %s does not publish %s", release.TagName, name)
}

func fetchChecksums(url string) ([]byte, error) {
	return fetchChecksumsWithTestFlag(url, false)
}

// fetchChecksumsWithTestFlag downloads the checksums file under the same URL
// rules as downloadAssetWithTestFlag, reading at most maxChecksumsBytes.
func fetchChecksumsWithTestFlag(url string, allowTestMode bool) ([]byte, error) {
	if err := validateGitHubURLWithTestFlag(url, allowTestMode); err != nil {
		return nil, fmt.Errorf("URL validation failed: %w", err)
	}

	httpClient := newUpdateHTTPClient(60*time.Second, allowTestMode)
	resp, err := httpClient.Get(url) // #nosec G107 -- URL is validated above to ensure it's from trusted GitHub domains
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			util.Debug("Failed to close response body:", closeErr)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed with status %d", resp.StatusCode)
	}
	if resp.ContentLength > maxChecksumsBytes {
		return nil, fmt.Errorf("%s is larger than %d bytes", checksumsAssetName, maxChecksumsBytes)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxChecksumsBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxChecksumsBytes {
		return nil, fmt.Errorf("%s is larger than %d bytes", checksumsAssetName, maxChecksumsBytes)
	}
	return data, nil
}

// parseChecksums reads sha256sum output, one "<digest>  <name>" per line (or
// "<digest> *<name>" in binary mode), into a map from file name to lowercase
// hex digest. Any malformed line fails the whole file rather than being
// skipped, since a damaged checksums file proves nothing.
func parseChecksums(data []byte) (map[string]string, error) {
	sums := make(map[string]string)
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		digest, name, ok := strings.Cut(line, " ")
		name = strings.TrimLeft(name, " *")
		if _, hexErr := hex.DecodeString(digest); !ok || name == "" ||
			len(digest) != sha256.Size*2 || hexErr != nil {
			return nil, fmt.Errorf("malformed line %d in %s", i+1, checksumsAssetName)
		}

		digest = strings.ToLower(digest)
		if prev, seen := sums[name]; seen && prev != digest {
			return nil, fmt.Errorf("%s lists conflicting checksums for %s", checksumsAssetName, name)
		}
		sums[name] = digest
	}

	if len(sums) == 0 {
		return nil, fmt.Errorf("%s lists no checksums", checksumsAssetName)
	}
	return sums, nil
}

// verifyAssetChecksum checks the file at path against the digest sums lists for
// assetName.
func verifyAssetChecksum(path, assetName string, sums map[string]string) error {
	want, ok := sums[assetName]
	if !ok {
		return fmt.Errorf("%s has no entry for %s", checksumsAssetName, assetName)
	}

	got, err := fileSHA256(path)
	if err != nil {
		return fmt.Errorf("failed to hash %s: %w", assetName, err)
	}

	if got != want {
		return fmt.Errorf("checksum mismatch for %s: expected %s, got %s", assetName, want, got)
	}
	return nil
}

// verifyUpdateBinary runs the verified update candidate with --version before
// it can replace the current executable. It catches truncated binaries, wrong
// architectures and releases that cannot start, keeping the backup untouched.
func verifyUpdateBinary(path string) error {
	if runtime.GOOS != "windows" {
		// #nosec G302 -- the verified update binary must be executable by the user.
		// Owner-only; the candidate has to be executable to be probed.
		if err := os.Chmod(path, 0o700); err != nil { // nosemgrep
			return fmt.Errorf("failed to make update executable: %w", err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), updateProbeTimeout)
	defer cancel()

	// #nosec G204 -- path is a checksum-verified release asset and args are fixed.
	cmd := exec.CommandContext(ctx, path, "--version") // nosemgrep
	cmd.WaitDelay = 5 * time.Second
	output, err := cmd.CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("updated executable did not finish --version within %s", updateProbeTimeout)
	}
	if err != nil {
		return fmt.Errorf("updated executable failed to run --version: %w", err)
	}
	versionOutput := strings.TrimSpace(string(output))
	if !strings.HasPrefix(versionOutput, "GoAnime v") {
		return fmt.Errorf("updated executable reported an unexpected version: %q", truncateText(versionOutput, 100))
	}
	return nil
}

// fileSHA256 returns the lowercase hex SHA-256 digest of the file at path.
func fileSHA256(path string) (string, error) {
	if err := validateFilePath(path); err != nil {
		return "", err
	}

	// #nosec G304 - path is validated above
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil {
			util.Debug("Failed to close file:", closeErr)
		}
	}()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func updateBackupPath(currentExe string) string {
	return currentExe + updateBackupSuffix
}

func updateStagedPath(currentExe string) string {
	return currentExe + updateStagedSuffix
}

func updateMarkerPath(currentExe string) string {
	return currentExe + updateMarkerSuffix
}

func updateScriptPath(currentExe string) string {
	return currentExe + updateScriptSuffix
}

func updateLockPath(currentExe string) string {
	return currentExe + ".update.lock"
}

// writeUpdateMarker records the digest of the newly installed executable.
// CleanupAfterUpdate only deletes the backup when the running executable
// still matches this digest, which means the update actually booted.
func writeUpdateMarker(currentExe, digest string) error {
	markerPath := updateMarkerPath(currentExe)
	if err := os.WriteFile(markerPath, []byte(strings.ToLower(digest)+"\n"), 0o600); err != nil {
		return fmt.Errorf("failed to write %s: %w", markerPath, err)
	}
	return nil
}

func parseUpdateMarker(data []byte) (string, error) {
	digest := strings.ToLower(strings.TrimSpace(string(data)))
	if len(digest) != sha256.Size*2 {
		return "", fmt.Errorf("marker does not contain a SHA-256 digest")
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return "", fmt.Errorf("marker contains an invalid SHA-256 digest: %w", err)
	}
	return digest, nil
}

// CleanupAfterUpdate removes the backup, staged executable and helper script
// left by a completed update. It is safe to call on every start: without a
// marker it does nothing, and it only deletes the backup when the running
// executable matches the digest recorded by the updater. If anything does not
// match, the backup is deliberately kept so the user can restore it.
func CleanupAfterUpdate() {
	currentExe, err := osExecutableFn()
	if err != nil {
		util.Debug("Could not locate the executable for update cleanup:", err)
		return
	}
	if err := cleanupUpdateArtifacts(currentExe); err != nil {
		util.Warn("Could not finish update cleanup:", err)
	}
}

// Rollback restores the executable saved by the last update from the backup
// left next to it. It verifies the backup can start before replacing the
// current file, and is available as `goanime --rollback`.
func Rollback() error {
	currentExe, err := osExecutableFn()
	if err != nil {
		return fmt.Errorf("failed to get current executable path: %w", err)
	}
	lock, err := acquireUpdateLock(currentExe)
	if err != nil {
		return err
	}
	defer lock.release()
	return rollbackExecutable(currentExe)
}

func rollbackExecutable(currentExe string) error {
	backupFile := updateBackupPath(currentExe)
	if _, err := os.Stat(backupFile); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("no update backup found at %s", backupFile)
		}
		return fmt.Errorf("failed to read update backup: %w", err)
	}

	// On Unix the backup is executable under a plain filename and can be
	// probed directly. On Windows the .backup extension prevents execution,
	// so the local copy made by the updater is trusted and replaced by the
	// verified helper.
	if runtime.GOOS != "windows" {
		if err := verifyUpdateBinaryFn(backupFile); err != nil {
			return fmt.Errorf("update backup failed verification, current executable left untouched: %w", err)
		}
	}

	if err := replaceExecutableFn(currentExe, backupFile); err != nil {
		if errors.Is(err, errUpdateDeferred) {
			util.Info("Rollback will complete when you restart the application")
			return nil
		}
		return fmt.Errorf("failed to restore update backup: %w", err)
	}

	// The restored executable is in place. The helper on Windows finishes
	// after this process exits and still needs the backup, marker and staged
	// file; on Unix the rollback is complete now.
	for _, path := range []string{
		backupFile,
		updateStagedPath(currentExe),
		updateScriptPath(currentExe),
		updateMarkerPath(currentExe),
	} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			util.Debug("Failed to remove rollback artifact:", err)
		}
	}
	util.Info("Rollback completed. Restart the application to use the previous version.")
	return nil
}

func cleanupUpdateArtifacts(currentExe string) error {
	markerPath := updateMarkerPath(currentExe)
	// #nosec G304 - markerPath is derived from the running executable, not user input.
	data, err := os.ReadFile(markerPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to read update marker: %w", err)
	}

	expected, err := parseUpdateMarker(data)
	if err != nil {
		// A marker we cannot verify must never authorize deleting the backup.
		removeErr := os.Remove(markerPath)
		if removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return fmt.Errorf("invalid update marker (backup kept at %s); failed to remove it: %w",
				updateBackupPath(currentExe), removeErr)
		}
		return fmt.Errorf("invalid update marker (backup kept at %s): %w",
			updateBackupPath(currentExe), err)
	}

	current, err := fileSHA256(currentExe)
	if err != nil {
		return fmt.Errorf("failed to hash the running executable: %w", err)
	}
	if !strings.EqualFold(current, expected) {
		// The marker belongs to another build: the update was rolled back or
		// the binary was replaced by hand. Keep the backup, drop the marker so
		// the warning is not repeated on every launch.
		if removeErr := os.Remove(markerPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return fmt.Errorf("running executable does not match the update marker (backup kept at %s); failed to remove the marker: %w",
				updateBackupPath(currentExe), removeErr)
		}
		return fmt.Errorf("running executable does not match the update marker; backup kept at %s",
			updateBackupPath(currentExe))
	}

	// Remove the backup first. If it cannot be deleted, keep the marker so the
	// next start retries instead of leaving an unmarked backup behind.
	if err := os.Remove(updateBackupPath(currentExe)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to remove the update backup: %w", err)
	}
	if err := os.Remove(updateStagedPath(currentExe)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to remove the staged update: %w", err)
	}
	if err := os.Remove(updateScriptPath(currentExe)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to remove the update helper script: %w", err)
	}
	if err := os.Remove(markerPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to remove the update marker: %w", err)
	}

	return nil
}

func copyFile(src, dst string) error {
	// Validate source and destination paths
	if err := validateFilePath(src); err != nil {
		return fmt.Errorf("source path validation failed: %w", err)
	}
	if err := validateFilePath(dst); err != nil {
		return fmt.Errorf("destination path validation failed: %w", err)
	}

	// #nosec G304 - src path is validated above
	sourceFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := sourceFile.Close(); closeErr != nil {
			util.Debug("Failed to close source file:", closeErr)
		}
	}()

	// #nosec G304 - dst path is validated above
	destFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := destFile.Close(); closeErr != nil {
			util.Debug("Failed to close destination file:", closeErr)
		}
	}()

	_, err = io.Copy(destFile, sourceFile)
	if err != nil {
		return err
	}

	// Copy file permissions
	sourceInfo, err := os.Stat(src)
	if err != nil {
		return err
	}

	return os.Chmod(dst, sourceInfo.Mode())
}

func replaceExecutable(currentExe, newExe string) error {
	// On Unix systems (Linux, macOS), a rename atomically replaces the path
	// while the running process keeps using the old inode. The new binary is
	// fully written, synced and chmodded in the same directory first, so an
	// interrupted copy leaves the current executable untouched.
	if runtime.GOOS != "windows" {
		return replaceExecutableAtomic(currentExe, newExe)
	}

	// Windows handling - more complex due to file locking
	// We need to use a different approach for Windows
	tempName := currentExe + ".old"

	// Try to rename the current executable
	// This may fail if the executable is in use
	if err := os.Rename(currentExe, tempName); err != nil {
		// If rename fails, try a different approach
		// Create a batch script that will replace the executable after this process exits
		return createWindowsUpdateScript(currentExe, newExe)
	}

	defer func() {
		if removeErr := os.Remove(tempName); removeErr != nil {
			util.Debug("Failed to remove old executable:", removeErr)
		}
	}()

	// Copy new executable to current location
	if err := copyFile(newExe, currentExe); err != nil {
		// Try to restore the original executable if copy fails
		if restoreErr := os.Rename(tempName, currentExe); restoreErr != nil {
			util.Debug("Failed to restore original executable:", restoreErr)
		}
		return fmt.Errorf("failed to copy new executable: %w", err)
	}

	return nil
}

func replaceExecutableAtomic(currentExe, newExe string) error {
	dir := filepath.Dir(currentExe)
	// #nosec G304 -- newExe is a verified update or backup file next to the running executable.
	src, err := os.Open(newExe)
	if err != nil {
		return fmt.Errorf("failed to open new executable: %w", err)
	}
	defer func() {
		if closeErr := src.Close(); closeErr != nil {
			util.Debug("Failed to close new executable:", closeErr)
		}
	}()

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(currentExe)+".new-*")
	if err != nil {
		return fmt.Errorf("failed to create replacement file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupTmp := func() {
		if removeErr := os.Remove(tmpPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			util.Debug("Failed to remove replacement file:", removeErr)
		}
	}

	if _, err := io.Copy(tmp, src); err != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			util.Debug("Failed to close replacement file after copy error:", closeErr)
		}
		cleanupTmp()
		return fmt.Errorf("failed to copy new executable: %w", err)
	}
	// #nosec G302 - 0o755 is appropriate for executable files.
	if err := tmp.Chmod(0o755); err != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			util.Debug("Failed to close replacement file after chmod error:", closeErr)
		}
		cleanupTmp()
		return fmt.Errorf("failed to set executable permissions: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		if closeErr := tmp.Close(); closeErr != nil {
			util.Debug("Failed to close replacement file after sync error:", closeErr)
		}
		cleanupTmp()
		return fmt.Errorf("failed to flush new executable: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanupTmp()
		return fmt.Errorf("failed to close new executable: %w", err)
	}
	if err := os.Rename(tmpPath, currentExe); err != nil {
		cleanupTmp()
		return fmt.Errorf("failed to move new executable into place: %w", err)
	}
	// Best effort: persist the rename in the directory entry as well.
	// #nosec G304 -- dir is the directory containing the running executable.
	if dirHandle, err := os.Open(dir); err == nil {
		if syncErr := dirHandle.Sync(); syncErr != nil {
			util.Debug("Failed to sync executable directory:", syncErr)
		}
		if closeErr := dirHandle.Close(); closeErr != nil {
			util.Debug("Failed to close executable directory:", closeErr)
		}
	}
	return nil
}

func truncateText(text string, maxLen int) string {
	if len(text) <= maxLen {
		return text
	}
	return text[:maxLen] + "..."
}

// windowsUpdatePlan describes the files the post-exit helper needs. Paths are
// passed through environment variables, not interpolated into the batch text,
// so spaces, ampersands and parentheses in the install path stay intact.
type windowsUpdatePlan struct {
	currentExe string
	stagedExe  string
	backupFile string
	markerFile string
	scriptPath string
	digest     string
}

func removeUpdateArtifact(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		util.Debug("Failed to remove update file:", err)
	}
}

func prepareWindowsUpdate(currentExe, newExe string) (windowsUpdatePlan, error) {
	plan := windowsUpdatePlan{
		currentExe: currentExe,
		stagedExe:  updateStagedPath(currentExe),
		backupFile: updateBackupPath(currentExe),
		markerFile: updateMarkerPath(currentExe),
		scriptPath: updateScriptPath(currentExe),
	}

	digest, err := fileSHA256(newExe)
	if err != nil {
		return plan, fmt.Errorf("failed to hash the downloaded executable: %w", err)
	}
	plan.digest = digest

	if _, err := os.Stat(currentExe); err != nil {
		return plan, fmt.Errorf("current executable is unavailable: %w", err)
	}

	// Stage next to the target, not in the temp directory: PerformUpdate
	// removes the extraction directory before the helper gets to run.
	if err := copyFile(newExe, plan.stagedExe); err != nil {
		return plan, fmt.Errorf("failed to stage the update: %w", err)
	}

	stagedDigest, err := fileSHA256(plan.stagedExe)
	if err != nil {
		removeUpdateArtifact(plan.stagedExe)
		return plan, fmt.Errorf("failed to hash the staged update: %w", err)
	}
	if !strings.EqualFold(stagedDigest, digest) {
		removeUpdateArtifact(plan.stagedExe)
		return plan, fmt.Errorf("staged update does not match the downloaded executable")
	}

	return plan, nil
}

func (p windowsUpdatePlan) environment() []string {
	return []string{
		"GOANIME_UPDATE_TARGET=" + p.currentExe,
		"GOANIME_UPDATE_STAGED=" + p.stagedExe,
		"GOANIME_UPDATE_BACKUP=" + p.backupFile,
		"GOANIME_UPDATE_MARKER=" + p.markerFile,
		"GOANIME_UPDATE_SHA256=" + p.digest,
		"GOANIME_UPDATE_PID=" + strconv.Itoa(os.Getpid()),
	}
}

// windowsUpdateScript is the post-exit helper. It waits for the updater
// process to disappear, verifies the staged file, copies it over the target,
// verifies the result and restores the backup if anything fails. Only after a
// verified copy does it write the marker that authorizes the next start to
// delete the backup.
func windowsUpdateScript() string {
	return `@echo off
setlocal EnableExtensions DisableDelayedExpansion

set "TARGET=%GOANIME_UPDATE_TARGET%"
set "STAGED=%GOANIME_UPDATE_STAGED%"
set "BACKUP=%GOANIME_UPDATE_BACKUP%"
set "MARKER=%GOANIME_UPDATE_MARKER%"
set "EXPECTED=%GOANIME_UPDATE_SHA256%"
set "WAITPID=%GOANIME_UPDATE_PID%"

if not defined TARGET goto :fail
if not defined STAGED goto :fail
if not defined BACKUP goto :fail
if not defined MARKER goto :fail
if not defined EXPECTED goto :fail
if not defined WAITPID goto :fail

:wait
tasklist /FI "PID eq %WAITPID%" 2>nul | find /I "%WAITPID%" >nul
if not errorlevel 1 (
    ping -n 2 127.0.0.1 >nul
    goto wait
)

call :hash "%STAGED%"
if /I not "%HASH%"=="%EXPECTED%" goto :staged_mismatch

if not exist "%TARGET%" goto :fail
if not exist "%BACKUP%" (
    copy /Y "%TARGET%" "%BACKUP%" >nul 2>&1
    if errorlevel 1 goto :fail
)

set /a ATTEMPTS=0
:replace
copy /Y "%STAGED%" "%TARGET%" >nul 2>&1
if not errorlevel 1 goto :verify
set /a ATTEMPTS+=1
if %ATTEMPTS% GEQ 15 goto :restore
ping -n 2 127.0.0.1 >nul
goto replace

:verify
call :hash "%TARGET%"
if /I "%HASH%"=="%EXPECTED%" goto :success

:restore
copy /Y "%BACKUP%" "%TARGET%" >nul 2>&1
del /F /Q "%STAGED%" >nul 2>&1
del /F /Q "%MARKER%" >nul 2>&1
goto :fail

:success
> "%MARKER%" echo %EXPECTED%
del /F /Q "%STAGED%" >nul 2>&1
call :scheduleSelfDelete
exit /b 0

:staged_mismatch
del /F /Q "%STAGED%" >nul 2>&1
goto :fail

:fail
call :scheduleSelfDelete
exit /b 1

:scheduleSelfDelete
rem Deleting the running batch file before exit makes cmd lose the exit
rem code (it returns 0 even after "exit /b 1"). Let a detached child wait
rem for this process to end and remove the script afterwards.
set "SELF=%~f0"
start "" /B cmd /C "ping -n 2 127.0.0.1 >nul & del /F /Q "%SELF%" >nul 2>&1"
exit /b 0

:hash
set "HASH="
for /f "skip=1 delims=" %%H in ('certutil -hashfile "%~1" SHA256 2^>nul') do (
    if not defined HASH set "HASH=%%H"
)
set "HASH=%HASH: =%"
exit /b 0
`
}

// createWindowsUpdateScript stages the new binary and starts a helper that
// replaces the running executable after this process exits.
func createWindowsUpdateScript(currentExe, newExe string) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("createWindowsUpdateScript called on non-Windows platform")
	}

	plan, err := prepareWindowsUpdate(currentExe, newExe)
	if err != nil {
		return err
	}

	if err := os.WriteFile(plan.scriptPath, []byte(windowsUpdateScript()), 0o600); err != nil {
		removeUpdateArtifact(plan.stagedExe)
		return fmt.Errorf("failed to create update script: %w", err)
	}

	// Validate script path before executing
	if err := validateFilePath(plan.scriptPath); err != nil {
		removeUpdateArtifact(plan.scriptPath)
		removeUpdateArtifact(plan.stagedExe)
		return fmt.Errorf("script path validation failed: %w", err)
	}

	// Execute the script in the background. It waits for this PID, so it must
	// not be waited for here; the process has to exit for the copy to start.
	// #nosec G204 - scriptPath is validated above for safety
	cmd := exec.Command("cmd", "/C", "start", "", "/B", plan.scriptPath)
	cmd.Env = append(os.Environ(), plan.environment()...)
	if err := cmd.Start(); err != nil {
		removeUpdateArtifact(plan.scriptPath)
		removeUpdateArtifact(plan.stagedExe)
		return fmt.Errorf("failed to execute update script: %w", err)
	}

	util.Info("Created update script. The application will be updated after exit.")
	util.Info("Please close the application to complete the update.")

	return fmt.Errorf("%w: helper %s", errUpdateDeferred, plan.scriptPath)
}
