# Updating GoAnime

GoAnime can replace itself with the latest release and restore the previous
binary when needed:

```bash
goanime --update
goanime --rollback
```

The code lives in `internal/updater`.

## What it does

1. Takes an exclusive per-executable lock (`<executable>.update.lock`) before
   doing any work, so two `--update` or `--rollback` runs cannot race on the
   backup, staged file and marker. A second process reports that another update
   or rollback is already in progress. The lock file stays on disk; the kernel
   releases the lock when the process exits or crashes.
2. Asks the GitHub API for the latest release and compares its version with
   the running one using SemVer 2.0. Pre-releases and build metadata compare
   correctly, while historical versions with an optional `v`, fewer parts or
   leading zeros are still accepted.
3. If the release is newer, shows both versions and the first 300 characters
   of the release notes, and asks whether to update now.
4. On yes, downloads the release asset for the current platform:

   | Platform | Asset                                                                 |
   | -------- | --------------------------------------------------------------------- |
   | Windows  | `goanime-windows-<arch>.zip`, from which the executable is extracted   |
   | macOS    | `goanime-darwin-<arch>` when published, otherwise `goanime-darwin-universal` |
   | Linux    | `goanime-linux-<arch>`                                                |

   The lookup and every download hop must use HTTPS on a GitHub host
   (`github.com`, `api.github.com`, `objects.githubusercontent.com`,
   `release-assets.githubusercontent.com` or
   `github-releases.githubusercontent.com`); redirects are revalidated hop by
   hop (at most 10). Requests have a 10-minute timeout, responses are capped at
   512 MiB (both by `Content-Length` and while streaming), and the download is
   written to a private temporary file created with `os.CreateTemp` (`0600`,
   `O_EXCL`) rather than a fixed path. An oversized or failed download is
   rejected and its temporary file removed, never truncated.
5. Downloads `checksums-sha256.txt` and `checksums-sha256.txt.minisig` from
   the same release and verifies the minisign signature against the public key
   embedded in the binary (`trustedPublicKeys` in `internal/updater/minisign.go`;
   currently key ID `80C79C899B27D8B2`, public key
   `RWSy2CebiZzHgMdnf1JU4Ik3QlgVTQ+gpMKjbdE/dovVSgqaSM1N/5D0`). Only then does it
   read the checksums and compare the asset's SHA-256 digest. If the signature
   is missing or invalid, the build embeds no key, the asset is not listed, or
   the digest differs, the update stops and nothing is installed.
6. On Windows, after verification, extracts the executable from the zip with
   bounded entry sizes (an entry larger than the 512 MiB limit is rejected,
   never truncated).
7. Probes the verified new executable by running it with `--version` (30-second
   timeout) and requires output starting with `GoAnime v`. This happens after
   checksum verification and before the installed executable or its backup is
   touched.
8. Hashes the verified new executable and copies the current one to
   `<path>.backup`.
9. Replaces the executable (see the platform differences below). On Unix the
   replacement is written to a temporary file in the same directory, given
   executable permissions, flushed with `fsync`, renamed atomically over the
   target, and the directory is synced as well. On Windows, if the running
   executable cannot be renamed, a helper finishes the replacement after
   GoAnime exits.
10. Writes `<path>.update-pending` with the SHA-256 of the installed binary.

The backup is **not** deleted when the update command returns. On a normal
launch, `updater.CleanupAfterUpdate()` runs in `finishSuccessfulStart()` only
after the session ends normally (search home cancelled/continued, or playback
mode returns). It hashes the running executable and compares it with the
marker. Only a match removes the backup and temporary files. If the new binary
crashes, or fails before a normal session completes, the backup is kept so
`goanime --rollback` can restore the previous version. If the running binary
does not match the marker, the marker is removed and the backup is kept.

`goanime --rollback` takes the same exclusive update lock, requires
`<path>.backup` next to the executable, probes the backup with `--version` on
Unix before replacing anything, and restores it through the same replacement
path (on Windows the deferred helper verifies the staged copy and the installed
file). On Unix it then removes the backup, staged file, helper and marker; on
Windows the deferred helper finishes after the process exits and keeps those
files until it does. Restart GoAnime after the command to use the restored
version.

When there is nothing to update, it prints `You are running the latest
version!`. When you decline, it prints `Update cancelled by user`.

## Platform differences

On Linux and macOS the running executable is replaced atomically (a new file
is written, synced and renamed over the path), which works while GoAnime is
running. The new version is used from the next start.

On Windows a running executable is locked. If GoAnime cannot move it, it hands
the replacement to a helper that runs after GoAnime exits, and prints `Update
will complete when you restart the application`. With `--rollback`, the same
deferred path prints `Rollback will complete when you restart the application`.

### Windows: the post-exit helper

1. The verified new executable is copied to `goanime.exe.new` **next to the
   installed `goanime.exe`**. This is a stable path: the temporary download and
   extraction directory can be deleted before the helper runs.
2. `goanime.exe.update.bat` is written and started with the paths in
   `GOANIME_UPDATE_*` environment variables, so spaces, `&` and parentheses in
   `%LOCALAPPDATA%` do not break the batch file.
3. The helper waits for the GoAnime process ID to disappear, then:
   - checks the SHA-256 of the staged executable with `certutil -hashfile`;
   - copies the current executable to `goanime.exe.backup` if no backup exists;
   - copies the staged executable over `goanime.exe`, retrying up to 15 times;
   - verifies the SHA-256 of the installed file;
   - on success, writes `goanime.exe.update-pending` and deletes the staged
     file and itself;
   - on failure, restores `goanime.exe.backup`, deletes the staged file, and
     leaves the backup in place.

The helper deletes itself on success and on failure. The backup survives until
the new binary completes a normal session or the user runs `--rollback`.

## Files next to the executable

| File | Purpose | Removed |
| --- | --- | --- |
| `<executable>.backup` | Previous working binary (`goanime.exe.backup` on Windows) | After a verified successful session (`CleanupAfterUpdate`), or by `--rollback` on Unix |
| `<executable>.new` | Staged new binary | By the Windows helper after success or failure |
| `<executable>.update-pending` | SHA-256 of the installed binary | After a verified successful session, or on rollback |
| `<executable>.update.bat` | Windows post-exit helper | By the helper |
| `<executable>.update.lock` | Exclusive update/rollback lock | Left on disk; the kernel releases the lock when the process exits or crashes |

If a backup is left behind because the new version did not boot, run
`goanime --rollback`. As a manual fallback, close GoAnime and rename
`<executable>.backup` back to `<executable>`. The next start notices that the
running binary no longer matches the marker, keeps the backup and removes the
stale marker.

## Updating from 1.x on Windows

The 1.x updater writes the old helper, so it cannot install the corrected one
by itself. Windows users still on 1.x should download and run the v2.0.0
installer (or the portable ZIP) once. From v2.0.0 onward, `--update` uses the
flow above.

## Safety

- The release lookup and every download start at a GitHub address over HTTPS
  (`github.com`, `api.github.com`, `objects.githubusercontent.com`,
  `release-assets.githubusercontent.com` or
  `github-releases.githubusercontent.com`); any other starting URL or redirect
  target is refused. Download requests have a hard timeout and a 512 MiB size
  cap, and zip entries are size-checked before and during extraction.
- Every download is checked against the release's `checksums-sha256.txt`
  before anything is installed, and on Windows before the zip is extracted.
  The checksums are authenticated by a minisign signature made with an offline
  key (signed by the `release` job after a reviewer approves it, or by hand with
  `build/sign-release.sh`), so a compromised GitHub account or release cannot
  swap the binary and its checksum together. A build with no embedded key
  refuses every update.
- The downloaded executable is probed with `--version` after verification and
  before replacement. Concurrent `--update`/`--rollback` runs are blocked by
  the per-executable lock.
- Releases also publish an SPDX SBOM (`goanime-<version>.spdx.json`), SLSA build
  provenance and SBOM attestations, and are published from a draft so immutable
  release repositories lock every asset only after all uploads finish. GitHub's
  post-release verification job re-downloads the published assets and checks
  checksums, minisign and attestations; see the verification section in the
  README.
- Linux release binaries are built in pinned AlmaLinux 9 and require glibc
  2.34 or newer. macOS release binaries target macOS 13.0 or newer: both
  universal slices are checked for `LC_BUILD_VERSION minos 13.0`. Windows
  binaries require Windows 10 or newer. The Windows installer bundles the
  pinned `zhongfly/mpv-winbuild` release `2027-01-01-d24e7fb002`
  (`mpv-x86_64-20270101-git-d24e7fb002.7z`), verified by SHA-256 before
  extraction.
- The Windows binaries are not Authenticode-signed. Windows SmartScreen may
  warn on first launch. See the README for how to verify a download and what
  to do with the warning.
- Third-party notices and the license texts for bundled components ship in
  `THIRD_PARTY_NOTICES` in the repository and release assets (and next to
  `goanime.exe` in the Windows installation).

## Installations managed by a package manager

`--update` replaces the executable in place. If you installed GoAnime from the
AUR, Scoop, winget or Homebrew, update it through that package manager instead,
so the manager keeps track of the installed version.
