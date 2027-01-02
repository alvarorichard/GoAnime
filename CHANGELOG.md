# GoAnime Release Notes - Version 2.0.8

Release date: 2027-01-02

Updates are verified end to end, can be rolled back, and releases now carry an
SBOM and GitHub build/SBOM attestations. Linux builds are made on AlmaLinux 9
and macOS binaries target macOS 13.0.

## Fixes

- **`--audio english` picks the dub on HiAnime and Miruro** (#254), and `--audio japanese` the subtitled track. Both sources ignored the option and played the subtitled track. It wins over `GOANIME_HIANIME_AUDIO` and `GOANIME_MIRURO_AUDIO`, and a warning says when an episode does not have the track. Miruro episodes that carry both languages in one stream now play and download the one asked for, and asking for a quality no longer leaves them without sound.
- **AnimesFHD uses its new address**, `animesfhd.org`. Links from `animesfhd.net` still open, and progress saved from them is kept.
- **A sequel is matched to its own season** (#254). A result such as "Season 4" was looked up without the season, matched to the season 1 entry, and its episodes were saved as `S01E01` over the files of season 1. GoAnime now asks AniList for the season by name first and numbers the seasons from the entry it matches.

## Updater and rollback

- **`--update` verifies more and replaces safely.** Version comparison now follows SemVer 2.0, including pre-releases and build metadata. Every GitHub URL and redirect hop is validated, requests have a 10-minute timeout and a 512 MiB size cap, downloads use private `0600` temporary files, and zip extraction rejects entries over the size limit instead of truncating them.
- **The downloaded binary is probed before installation.** After the minisign signature and SHA-256 checks pass, the new executable is run with `--version`; a broken, missing or wrong-architecture binary is rejected while the installed copy and its backup remain untouched.
- **Backups survive until a successful session.** Unix replacement is atomic (`fsync`, rename and directory sync). The `.backup` is removed only by `CleanupAfterUpdate` after the new version completes a normal session, and an exclusive `.update.lock` prevents concurrent updates or rollbacks.
- **`--rollback` restores the binary saved by the last update.** It takes the same lock, verifies the backup before replacing anything on Unix, and works with Windows' deferred helper. See `docs/AUTO_UPDATE.md`.

## Release, supply chain and compatibility

- **Actions, containers and Windows mpv are pinned.** GitHub Actions use full commit SHAs, the AlmaLinux 9 and Arch Linux images use digests, and CI/release use the latest `zhongfly/mpv-winbuild` release (`2027-01-01-d24e7fb002`, `mpv-x86_64-20270101-git-d24e7fb002.7z`) verified by SHA-256 before extraction.
- **SBOM and attestations.** Releases publish `goanime-<version>.spdx.json`, SLSA build provenance for every binary, archive, installer and SBOM, and SPDX SBOM attestations; the checksum manifest remains signed with minisign. Tag, version files and the CHANGELOG heading/date are validated before building, releases upload as drafts and publish afterward so immutable releases work, and a post-release job re-downloads the assets to check checksums, minisign and attestations.
- **Linux glibc 2.34 and macOS 13.0.** Linux binaries are built inside pinned AlmaLinux 9, checked for `GLIBC_2.34` or older and started there; macOS universal binaries set `MACOSX_DEPLOYMENT_TARGET=13.0` and verify `LC_BUILD_VERSION minos 13.0` on both slices.
- **Third-party notices.** Added `THIRD_PARTY_NOTICES` with license texts and source offers for bundled mpv, Windows Terminal and Noto Sans CJK/GoAnime Glyphs; it ships in release assets and the Windows installer.

## Cloudflare solver removal

- **The former external Cloudflare solver integration was removed completely.** Its package, embedded browser profile, build script, documentation, environment variable and solver hooks in Goyabu and Pobreflix are gone. Goyabu remains off by default and blocked by Cloudflare; Pobreflix keeps direct files and the open RedeFlixApi player, falling back to the StartFlix panel for gated titles. The `GOANIME_POBREFLIX_PLAYER_URL` override was removed with the gated player path.

## Documentation and security

- **`SECURITY.md`** documents supported versions and private vulnerability reporting.
- **README, source and update docs were refreshed** with platform minimums, minisign verification, rollback, SBOM/attestations, the removal of the old Cloudflare solver, and Pomfy's current status (HTTP 403/challenge in the 2027-01-01 live check) and TMDB key precedence/public key-pool fallback (`TMDB_API_KEY` first, then the public pool; `GOANIME_POMFY_URL` for mirrors).
- **The bug report template** lists all 13 sources, update/rollback context and source override variables, with the current version placeholder.

## Known Limitations

Live checks on 2027-01-01 from a Brazilian residential connection:

- **Goyabu** and **Pomfy** returned HTTP 403/challenge. Goyabu stays off unless `GOANIME_ENABLED_SOURCES=goyabu`; Pomfy search still uses TMDB metadata, but playback needs its watch site to answer.
- **Pobreflix**'s Cloudflare Turnstile-gated player still does not play; direct files and the StartFlix panel fallback do.
- **AnimesROLL** subtitled One Piece episodes still have missing pieces from the site's host. The other titles tested play.

The other 11 checked sources were healthy and playable.

# GoAnime Release Notes - Version 2.0.7

Release date: 2026-12-22

Downloads work again for Pomfy and every other stream that goes through yt-dlp. Going back from a title shows the same results at once. Goyabu and cfsolve are switched off.

## Search and downloads

- **Going back from a title keeps your search results** (#218). The list reopens at once, on the title you opened, with its version and your filter, instead of asking every source again. If you opened a title while sources were still answering, their results are in the list when you come back.
- **`GOANIME_DOWNLOAD_DIR` sets the default download folder** (#247) for anime, movies and TV. It must be under your home folder and is created if missing. `-o` wins over it, and it wins over the folder saved with `--set-download-dir` or in the download library.

## Fixes

- **Downloads through yt-dlp work again.** Version 2.0.6 passed one of yt-dlp's options as if it were a second video, so yt-dlp stopped with `Fixed output name but more than one file to download`. Every Pomfy title was affected, because its audio comes in separate tracks, and so was any stream that the built-in downloader hands to yt-dlp.
- **Pomfy says when its player refuses you.** When the player's host answers HTTP 403 or 429, GoAnime now says that the connection was refused and to try later, instead of saying that the title has no player.
- **AnimesDigital lists long titles whose page links are broken**, such as Fairy Tail (2018), Digimon Universe and Digimon Ghost Game. They showed no episodes at all.
- **StartFlix's optional 2Embed fallback plays again.** The host ties each video address to the program that asked for it, and GoAnime asked as one browser and played as another, which got HTTP 403. It also skips servers that hide the video inside an image, which mpv cannot play. The fallback is still off unless `GOANIME_2EMBED_URL` is set.

## Goyabu and cfsolve

- **Goyabu is unavailable.** Cloudflare blocks it, and cfsolve, the tool that used to get past it, no longer does. Goyabu stays out of the search, which no longer spends time on a check that fails, and the sources screen says why. On a network that Cloudflare does not challenge, `GOANIME_ENABLED_SOURCES=goyabu` still turns it on.
- **cfsolve is no longer included or downloaded.** Its author stopped maintaining it on 2026-12-22. Releases do not carry it any more. `GOANIME_CFSOLVE_BIN` still accepts a binary of your own, and `GOANIME_CFSOLVE_AUTODOWNLOAD` has no effect.
- The copy that earlier versions left in the `cfsolve` folder of the GoAnime config folder is not used and can be deleted.

## Dependencies

- `github.com/charmbracelet/x/ansi` v0.12.2, and the indirect `bitset` v1.30.1, `go-colorful` v1.5.0, `go-runewidth` v0.0.34 and `golang.org/x/exp`.

## CI

- CI and releases no longer build cfsolve, and its weekly update is gone. Each release binary is still started before it is published, the Linux ones also on AlmaLinux 9.
- Both Mac binaries are built on one machine, so a run is less likely to stall when GitHub has no macOS runner free.

## Known Limitations

Seen in live tests on 2026-12-22 from a Brazilian residential connection:

- **Pobreflix**'s site was down (HTTP 504). Its player behind Cloudflare's Turnstile does not play; titles with a direct file or that the StartFlix panel carries do not need it.
- **AnimesROLL**: subtitled One Piece episodes have missing pieces, because part of the video is gone from the site's host. The other titles tested play.
- **Pomfy** may refuse a connection for a while after many requests.

# GoAnime Release Notes - Version 2.0.6

Release date: 2026-12-16

Color themes for the terminal interface, a download library with a folder picker, and AnimesDigital listing long titles again. Goyabu and Pobreflix's Turnstile-gated player do not work in this version's live tests; see Known Limitations.

## Themes

- **The original Evangelion layout is back as a choice.** `evangelion-classic`, `evangelion-01-classic` and `evangelion-02-classic` keep the first design of each unit: warning stripes, the monitor frame, the PATTERN BLUE plate, SEELE's monoliths, the MAGI panel, the synchro graphs, the launch sequence while loading and the Japanese captions. The quiet themes remain the ones named `evangelion`, `evangelion-unit01` and `evangelion-unit02`.
- **The Evangelion themes are quieter.** The warning stripes, the monitor frame around every screen, the PATTERN BLUE plate, the NERV signature on every rule, SEELE's monoliths, the MAGI panel and the sync graphs are gone from the layout. Red and stripes are kept for failures, and the countdown is red only in the last tenth of an episode. Screens are named plainly (`DOWNLOADS`, `EPISODES`) instead of in military terms, and a download shows the real percentage, speed and time left.
- **The Evangelion themes lose their captions.** The `TITLE // 漢字` labels are gone: Japanese stays in the opening, in a finished or failed download, and in an episode's title card. The second accent color is now neutral, frames are one light line instead of a heavy double, and the right-hand panel is one block with no nested frames. The loading screen no longer shows invented launch steps; it names the work and sweeps a hairline. The block-letter logo and the Browning quote are replaced by a plain spaced title.
- **Loading and transitions for every theme.** The loading screen (the name of what loads and a sweeping hairline) and the opening wipe of each screen now belong to all colored themes, in their own colors, not only to Evangelion. The countdown, the bar glint and the boot sequence stay Evangelion's. `GOANIME_NO_ANIMATION=1` and plain mode keep every theme still.
- **The Evangelion home no longer repeats the name.** The spaced `G O A N I M E` is replaced by an emblem of two A.T. Field octagons under the search box, shown on terminals at least 30 rows tall. The other themes are unchanged.
- **The terminal interface has color themes.** Press `F3` (or `Ctrl+T`) on the search home screen to open the themes screen. Moving the highlight applies that theme to the whole screen at once, with no restart; `Enter` keeps it and saves it for the next launch, and `Esc` puts the previous one back. The footer and the help overlay list the key.
- Twelve themes ship with GoAnime: `goanime` (the default, unchanged), `high-contrast`, `dracula`, `nord`, `gruvbox`, `catppuccin`, `tokyo-night`, `solarized-dark`, `solarized-light`, `evangelion`, `evangelion-unit01` and `evangelion-unit02`. The three Evangelion themes also change the layout into the NERV control room: warning stripes, framed panels, a battery countdown of the time left with its synchro ratio, and the three MAGI voting while the sources answer. They are animated with colors and text only (traveling stripes, blinking countdown, a boot sequence any key skips), and `GOANIME_NO_ANIMATION=1` keeps them still. Every screen follows: a monitor frame and a console title on each, a transition between screens, a full-screen loading sequence for searches, episodes and streams, a data transfer screen for downloads, and console-style forms. The home screen becomes a command center: title card, framed console, a status board with the battery countdown or the local time and the three MAGI, SEELE's monoliths and a synchro graph, with details fans know, such as episodes numbered as the title cards write them. `goanime` and `high-contrast` follow a dark or light terminal; the others keep their own palette on either.
- **Your own themes.** A theme is a JSON file in the `themes` folder of the GoAnime config folder (`~/.config/goanime/themes/` on Linux, `~/Library/Application Support/goanime/themes/` on macOS, `%APPDATA%\goanime\themes\` on Windows). It can start from a built-in theme with `base` and set only the colors it changes. On the themes screen, `n` writes an editable copy of the highlighted theme and `r` reads the files again, so an edit shows without leaving the screen. A file with an unknown or unreadable color, or a bad name, is skipped with a warning; a theme with text that is hard to read is marked `low contrast`.
- New options: `--theme NAME` uses a theme for one run, `--list-themes` lists them, `--set-theme NAME` saves one as the default, and `--new-theme NAME [--theme-base THEME]` creates a theme file. `GOANIME_THEME` now also takes a theme name; `dark`, `light` and `auto` keep their meaning.
- The theme comes from `--theme`, then `GOANIME_THEME`, then the saved choice, then `goanime`. The plain interface (`--plain`, `NO_COLOR`, `TERM=dumb`) has no colors, so themes do not change it.

## Download library

- **Your downloads have their own screen.** Press `F4` (or `Ctrl+O`) from Search or Episodes, or run `goanime --downloads`, to browse local videos and play them in mpv. It searches by title, season or file name, sorts by date, name or size, and keeps your search text and selection while you browse. `--list-downloads` prints dates, sizes and paths.
- **Choose where downloads go.** Press `d` in the library to browse folders and drives and save a destination for anime, movies and TV; `n` creates a folder. GoAnime creates it only after you confirm, and checks that it can write there. `--set-download-dir PATH` and `--reset-download-dir` do the same from the command line. Files already downloaded stay where they are.
- If the saved drive is not available at startup, GoAnime says so and uses the default folders for that run. `-o` or `--download-dir` still overrides the destination once.

## Fixes

- **AnimesDigital lists long titles again.** Titles with more than one page of episodes, such as One Piece and Bleach, showed none after the site renamed its pages.
- The Japanese labels no longer draw as boxes in a terminal that falls back to a Chinese font, as WezTerm does on a Mac that is not set to Japanese: they use only kanji that Chinese fonts have too. `検索` is now `探索`, `続き` is `再開`, and the episode numbers of the Evangelion themes use the everyday numerals (第十九話).

## Pobreflix

- **A listed player host that no longer exists is replaced.** The catalog still lists `redeflixapi.click`, which stopped resolving. GoAnime asks the same page on `redeflixapi.my`, `.cfd` and `.bar`, in that order. That player is behind a Turnstile gate, which cfsolve does not currently pass (see below).

## Dependencies

- Go 1.27.5.
- `charm.land/bubbletea/v2` v2.2.0 to v2.4.1, `github.com/charmbracelet/x/ansi` v0.12.1 and `ultraviolet` to 4a8c41abade1.
- `github.com/mattn/go-sqlite3` v1.14.53 to v1.14.55.
- `golang.org/x/crypto` v0.62.0, `net` v0.65.0, `sys` v0.51.0, `term` v0.49.0 and `text` v0.45.0.
- The cfsolve profile follows upstream's latest commit (`044267b6`).

## CI

- **The daily source check now tests playback.** For each source it searches, lists episodes, resolves a stream and downloads the start of the video, following playlists to the first segment. A search that answered while no episode could be listed used to pass.

## Known Limitations

Seen in live tests on 2026-12-16 from a Brazilian residential connection:

- **Goyabu** answers HTTP 403, even with cfsolve `044267b6`. It stays off by default.
- **Pobreflix**'s Turnstile-gated player does not play: cfsolve `044267b6` stops with `the script installs no program runner`. Titles that list a direct file or that the StartFlix panel carries still play.
- **AnimesDigital**: some long dubbed titles, such as Dragon Ball Z Dublado, still list no episodes, because the old address of the page cannot be derived from the title.
- **StartFlix**'s 2Embed fallback refuses the video with HTTP 403.

# GoAnime Release Notes - Version 2.0.5

Release date: 2026-12-05

Goyabu and Pobreflix's gated player work again, the terminal interface can be used in Brazilian Portuguese, and Pluto TV returns more results and seeks faster.

## Terminal interface

- The dragon animation plays on the first compatible interactive launch. Press `Esc` to skip it.
- Set `GOANIME_SKIP_INTRO=1` to skip the first-launch dragon animation and open search directly with the usual colors and theme.
- Press `F2` on the search screen to select and save English or Brazilian Portuguese. The language applies to search, favorites, episode selection, playback menus and download screens.

- Press `F1` for contextual help, including while editing a search. The search screen shows the focused action and explains how many characters are needed to search.

## Pluto TV

- Search asks the catalog for up to 100 mixed results instead of 60, so movies and series appearing later in busy searches are included. A Brazilian catalog check of the query `amor` returned 89 playable titles, including titles beyond the former cutoff.
- Movie editions use a release year from Pluto TV's record when it matches an edition found by the other catalogs. When its date does not identify a known edition, the result remains available in its own row.
- Seeking within a Pluto TV movie or series reuses downloaded segments and keys from a shared 64 MiB memory cache. In a local 720p test of *Shaft*, four seeks resumed in 33–59 ms after their segments were cached.

## Fixes

- Skip the loading animation when terminal input or output is unavailable to avoid a Windows console hang.
- Honor canceled Pluto TV segment requests even when the segment finishes at the same time. Other callers can still use the shared download.

## Pomfy

- Series open again when the season API (`api.pomfy.stream`) does not answer, as on 2026-12-03: after 8 seconds the season is listed from the episode count on the title's `pomfy.my` page. Episodes are then named by number only, and one the count includes but that has no player yet fails when picked. A live check listed Dexter's first season and resolved its first episode.

## Pobreflix

- **The Turnstile-gated player plays again.** After the widget is answered, the player host now serves its gate once more unless the reload also names, in `er`, the page the widget was answered on. GoAnime sends the player's own address, as a browser does.
- **A dead listed player no longer ends the title.** The catalog still lists `redeflixapi.click`, which stopped resolving. When every listed player fails and cfsolve is available, GoAnime now tries the player host's page for the title's TMDB id before the StartFlix fallback.
- When the player refuses the request with HTTP 403, GoAnime now says so, stops asking that host and goes on to the next server or the fallback. If nothing else plays, the error names the refusal and suggests another source.

## cfsolve

- **Goyabu clears its Cloudflare challenge again.** The committed `cfsolve.lock` and browser profile move to upstream [bf03ab6d8493](https://github.com/chris124567/cfsolve/commit/bf03ab6d8493a7c5fdfce5b713f2f1c5ae2f872a) ("fix for new build", 2026-12-04), so `go test`, local builds and `get-cfsolve.sh --build` use it. The previous commit got HTTP 403. Release builds keep following upstream's latest commit.

## Dependencies

- `charm.land/bubbletea/v2` v2.1.1 to v2.2.0, no longer held back, with `github.com/charmbracelet/x/ansi` v0.12.0 and `ultraviolet` to 39a299002c94.
- `github.com/lrstanley/go-ytdlp` v1.5.7 to v1.6.1 and `golang.org/x/crypto` v0.59.0 to v0.60.0.
- Indirect: `github.com/ulikunitz/xz` v0.5.18 and `golang.org/x/exp` to 32bfc6760be1.

## CI

- The mutation guards run in their own job, split into three parallel shards.
- A newer push no longer cancels the CI run of an earlier one; only pull request runs are replaced.
- CI binaries are built with CGO, so they track watch progress like release binaries; the build fails if one comes out without it.
- The source health workflow runs every diagnostic even after one failed.

## Known Limitations

Seen in live tests on 2026-12-05 from a Brazilian residential connection:

- **Goyabu** stays off by default. Enable it on the sources screen or with `GOANIME_ENABLED_SOURCES=goyabu`.
- **Pobreflix**'s RedeFlixApi player is down: `redeflixapi.click` does not resolve, and the earlier `redeflixapi.bar` redirects to a host that answers HTTP 520. Gated titles play through the other player, which needs cfsolve.

# GoAnime Release Notes - Version 2.0.4

Release date: 2026-11-27

Miruro joins HiAnime as a second English source, dubbed Pobreflix titles play again behind the Turnstile gate RedeFlixApi added on 2026-11-24, and release executables now carry cfsolve inside them, Intel Macs included. A title whose source already names its AniList entry is looked up by that id instead of by name, and every library but bubbletea, held back for a Windows hang, is on its latest release. 92 files changed, +8,358 / −2,134 lines; 23 of those files are tests, and 3,359 of the changed lines are the cfsolve profile, regenerated for the new upstream commit.

## New source

- **Miruro (miruro.cx), English, subbed and dubbed.** Upstream ani-cli moved from hianime.at to miruro.cx on 2026-11-25 ([pystardust/ani-cli#1993](https://github.com/pystardust/ani-cli/pull/1993)). HiAnime still plays, so GoAnime keeps it and adds Miruro beside it: either can go down without leaving GoAnime with no English source. It is on by default, searched on the ALL and ENGLISH tabs and alone with `--source miruro`, listed on the sources screen (`ctrl+s`), tried after HiAnime when an episode falls back to another source, probed by the health check, and in the SDK as `types.SourceMiruro`.
- **Three requests, no key.** Search, the episode list and an episode's sources each come from the site's own data endpoint. Results carry the AniList and MAL ids, and titles AniList marks as not yet released are left out (their watch page lists no episodes).
- **The first mirror that answers is played.** Each episode lists several mirrors per audio track. GoAnime tries at most eight, the preferred audio first and then in the site's own order, and plays the first whose playlist answers, sending the Referer and Origin that mirror's CDN checks (one family answers 403 without the Origin).
- **Subtitles.** A subtitled episode uses separate subtitle files when the mirror has an English or Portuguese one, and burned-in subtitles otherwise; only English and Portuguese files are offered. `GOANIME_MIRURO_AUDIO=dub` prefers the dub, and an episode without one plays subtitled.

## Bug Fixes

- **Dubbed Pobreflix titles play again.** Since 2026-11-24 the RedeFlixApi player (now on `redeflixapi.click`) shows a Turnstile form before its ticket page. GoAnime no longer recognised the page as RedeFlixApi, so every dubbed title was treated as gated. It now answers that Turnstile with cfsolve, submits the form the way the page's script does and carries on with the ticket flow; without cfsolve the player is skipped as gated, as before. The Turnstile parser also stopped reading a `<form action="...">` attribute as the widget's action.
- **A title whose source names its AniList entry is looked up by that id.** The AniList lookup after a pick always searched by title and then overwrote the AniList and MAL ids with whatever it matched, so a source that already knew the exact entry lost it, and a title shared by several seasons could land on the wrong one. When the result carries an AniList id (Miruro's do), GoAnime reads that entry directly, remembers the answer, and falls back to the title search only if the id lookup fails; during an AniList outage it does not try the title search either.

## cfsolve

- **Release executables carry cfsolve.** Each release binary embeds the cfsolve build for its own platform and unpacks it into GoAnime's config folder (`goanime/cfsolve` under the system's user config directory) on first run, so Goyabu and the gated Pobreflix players work with no download. `GOANIME_CFSOLVE_BIN` still takes precedence, and a build without the embedded binary keeps the signed download as its fallback. The macOS universal binary carries one solver per architecture. A solver already in that folder is kept only when it holds exactly the bundled bytes: a file of the same size is not taken for the same build, so an upgrade never keeps a stale solver (an older bundle, a download, a local build) that this version's profile would refuse, and a kept one gets its executable bit back if a copy or a restore dropped it. On an SSD the check of a 20 MB solver takes a few milliseconds.
- **A release is never published without the solver.** Each release binary is started the way a new user starts it, with an empty config folder, before anything is published: it must unpack the solver it carries, byte for byte the bundled one, and that solver must start; the Linux binaries are also started in AlmaLinux 9 (`scripts/check-bundled-cfsolve.sh`). A platform whose solver is missing, fails to build or does not start stops the release, and all five solvers must be among the release assets. CI runs the same check on every binary that carries a solver; there a failed cfsolve build still only leaves that binary without it.
- **The Linux solvers start on older distributions.** Built on Ubuntu 24.04, the amd64 solver needed glibc 2.38 (BoringSSL's `strtoull` became `__isoc23_strtoull`), so on Ubuntu 22.04, Linux Mint 21, Pop!_OS 22.04, Debian 12 and RHEL 9 GoAnime ran but its solver did not, and Goyabu and the gated Pobreflix players failed. The Linux solvers are now built in AlmaLinux 9, whose glibc 2.34 is the oldest GoAnime itself runs on, and `cfsolve-build.yml` refuses one that needs anything newer or does not start there. The Actions cache key changes with it, so no older build is reused.
- **Intel Macs get cfsolve.** It is cross-compiled for `x86_64-apple-darwin` on the Apple Silicon runner and published as `challenge-darwin-amd64`. It has not been run on Intel hardware yet.
- **Builds follow upstream's latest commit.** Releases used to build the commit pinned in `cfsolve.lock`, so an upstream fix reached users only after a pin was merged. The new `cfsolve-build.yml` workflow reads upstream's HEAD once per run and builds it for the five platforms; each GoAnime build moves the embedded profile to that same commit before `go build`, because cfsolve refuses a profile from another reference build. A failed cfsolve build never fails CI, and the release notes name the commit a release was built from. The on-demand Goyabu check in `source-health.yml` builds upstream's latest commit too, instead of installing the latest release's binary. The committed lock, used by `go test`, local builds and `get-cfsolve.sh --build`, moves to upstream 3d2f67ed56df ("fix for new build", 2026-11-26).
- **CI artifacts and local builds bundle it too.** `scripts/get-cfsolve.sh --bundle GOOS GOARCH` puts that platform's binary from the latest release in the embed folder, after checking it against the release's checksums (and their signature when minisign is installed). `ci.yml` and the `build/*.sh` scripts call it before `go build`, and `build/buildwindows.ps1` does the same with its own SHA-256 check; a failure only warns and the build goes on without the solver.
- **Windows checkouts.** `update-cfsolve.sh` and `get-cfsolve.sh` strip carriage returns from the lock, whose repository URL kept a trailing `\r` on a Windows checkout and made `git clone` refuse it. `cfsolve-windows-trial.yml` is removed, since CI now builds the Windows solver on every push.
- **The weekly `cfsolve-update.yml` warns** when upstream's latest commit does not clear Goyabu's gate, since the next release would ship it anyway.

## Dependencies

- `charm.land/bubbles/v2` v2.2.1 to v2.2.2.
- `github.com/lrstanley/go-ytdlp` v1.5.6 to v1.5.7. It pins yt-dlp 2026.11.23 (was 2026.10.26), the version GoAnime downloads when it manages its own copy.
- Indirect: `github.com/klauspost/compress` v1.20.5, `github.com/wzshiming/socks5` v0.10.0, `golang.org/x/exp` to d6646c509b6d (2026-11-24), and `github.com/rivo/uniseg` to the 2026-11-10 pre-release commit that bubbles v2.2.2 requires.
- **Held back: `charm.land/bubbletea/v2` stays at v2.1.1**, with `github.com/charmbracelet/x/ansi` v0.11.10 and `ultraviolet` a45b7c86333f, the versions 2.0.3 shipped with. Every later bubbletea (v2.1.2, v2.1.3, v2.2.0) closes the terminal it opens, when stdin is not one, as soon as a screen exits; on Windows without a console that close waits forever for a read still in progress, and the Windows tests hung for ten minutes in `internal/appflow` and `internal/download`, at the end of a `huh` spinner: the hang 2.0.1 already found in v2.1.2, still there. Dependabot no longer offers those versions.
- Go stays at 1.27.4, the latest release. Every other module in `go.mod` is on its latest version; the copies of the enetx modules stay frozen (see 2.0.3). `go mod verify` passes and `govulncheck` finds no vulnerabilities.
- CI: golangci-lint v2.14.0 to v2.15.0, `github/codeql-action` v4.37.4 to v4.39.5. The other Actions are pinned to major tags that already resolve to their latest releases.

## Docs

- `SOURCES.md`, `SCRAPING_INTEGRATION.md`, both READMEs, the SDK docs, `goanime -h` and the bug form name Miruro; the READMEs and `SOURCES.md` document `GOANIME_MIRURO_AUDIO`. `CFSOLVE.md` and `SOURCES.md` describe the bundled solver, the new platform and which commit ships.
- Fixed what was already wrong there: the SDK docs missed AnimesFHD and Pluto TV, the priority list in `ADDING_A_SOURCE.md` was out of date, two docs named a function that no longer exists, and `SOURCES.md` still said Windows had no cfsolve build.

## Tested

The Miruro chain was run against the live site on 2026-11-27 (search, episodes, and the subbed and dubbed streams at best and 720p, then the playlist and the first subtitle fetched with the headers the scraper hands out) and through the source registry. With the Apple Silicon solver CI built from upstream's latest commit and the profile from that commit, the pair this release ships, the live tests passed on 2026-11-27 (and again on Debian 12 amd64, glibc 2.36, with the amd64 solver built in AlmaLinux 9, which needs glibc 2.34 where the Ubuntu-built one needed 2.38 and did not start there): Pobreflix cleared the RedeFlixApi gate for *Todo Poderoso*, resolved the dubbed stream and got HTTP 206 `video/mp4` for the first 64 KiB of the signed media URL, and Goyabu cleared its gate and reached a stream. The gate fix also has offline tests over the gate page. Offline, Miruro has unit tests for every function against a scripted site and CDNs, a fixture in the site's exact wire format that 22 fixture mutants must each break, and tamper metatests for the stream order, subtitles, variants and redirects; mutation testing built 364 mutants, and the 12 that survive change only logging or nothing observable. The AniList id lookup has a scenario table shared by its unit test and a metatest. A GoAnime linux/amd64 build was run through `check-bundled-cfsolve.sh` on Ubuntu 22.04: with the Ubuntu-built solver it fails (`GLIBC_2.38' not found`), with the AlmaLinux-built one it passes; the macOS CI build passes it on a Mac with an empty home folder. The script has a case table run against fake GoAnime and solver binaries, and a metatest that tampers with each of its checks. The bundled-solver check has a case table (same and different bytes at chunk edges, other sizes, a directory) shared by its unit test and a metatest whose mutants, the old size-only check among them, must each fail it, plus mutation testing of the code itself. After the library updates, `go test -short -race ./...` passes on every package on macOS, the mutation guards pass, and golangci-lint v2.14.0 and v2.15.0 report no issues.

## Known Limitations

- Everything listed under 2.0.3, 2.0.2 and 2.0.1 still applies.
- Release executables are larger because they carry cfsolve: by about 20 MB (Apple Silicon) to 38 MB (Windows), going by the 2.0.3 solver assets.
- The Intel Mac solver is only started under Rosetta in CI; it has not yet cleared a gate on an Intel Mac.
- The latest release's solver, which `get-cfsolve.sh` and the `build/` scripts bundle, can be refused by a checkout whose `cfsolve.lock` names another commit; `get-cfsolve.sh --build` builds the matching one.
- Miruro depends on the site's data endpoints and on mirrors that change often; when none of the eight mirrors tried answers, the episode falls back to another source like any other.

---

# GoAnime Release Notes - Version 2.0.3

Release date: 2026-11-23

A hotfix for 2.0.2. The results screen no longer folds a remake into its original (iCarly 2021 could not be reached), Pobreflix works again after the site was rebuilt, two bugs from the first minutes of a run are fixed, and the build no longer depends on a GitHub account that disappeared. Nothing new is added. 43 files changed, +2,946 / −138 lines; 19 of those files are tests, and four of the fixes ship a guard of code mutants the tests must fail on (43 mutants in all).

## Bug Fixes

- **A remake or revival is its own row in the results.** The screen grouped results by title alone, so iCarly (2007) and iCarly (2021), which TopCine and StartFlix list under one name, became one row showing the first result's year; the 2021 series, the one that plays, could not be picked. A movie or a series now groups by title, kind (a movie never joins its own series) and release year. An anime never splits by year, because each source reports the year of a different season, and a copy that names no year joins the first row it fits.
- **StartFlix names the year of titles that share a name.** Its search page gives no year for those results (only the IMDb score). When a search returns the same title more than once without a year, GoAnime now reads the year from each title page (at most six pages, remembered, and a page that fails leaves the result as it was). Note that StartFlix's slugs run the other way from TopCine's: `/series/icarly-2/` is the 2021 one.
- **A copy with no year gets the original's year.** Pluto TV lists series with no year, so its iCarly (2007) joined the 2021 row. When the results already disagree about a title's year and one copy has none, GoAnime asks IMDb's keyless suggestion list and gives the copy the earliest year IMDb lists for that exact title and kind. It runs only in that case, asks at most three titles per search, remembers the answer, and a failed lookup changes nothing.
- **Pobreflix works again.** The site was rebuilt on 2026-11-23 and four things broke: the client started on `pobreflixtvfree.cv`, which redirects to `.cc` with the query string dropped, so the first search of every run came back empty (it now starts on `.cc`, and asks the new mirror again, once, when a redirect drops the query); the old `/api?action=catalog` endpoint became a redirect loop that was retried three times for nothing (it is tried once); the sitemap fallback did not know the new `sitemap-posttype-filme.<year>.xml` and `sitemap-posttype-serie.<year>.xml` files and reported "no movie/series files" (it reads them); and the year the site's search names was thrown away (it is kept).
- **What a run prints stays on the screen at exit.** `goanime --version`, `-h` and every error printed after a screen ("download failed", "Search cancelled.", "All episodes downloaded") were pushed out of sight the moment they appeared, because every exit cleared the viewport. That clear hid a cursor bug in the exit reset, which is fixed, and the exit now clears nothing. A `--source` that names no source (`animfire`) searched every source without a word; it is refused now, naming the valid ones, and Pomfy is in the `--source` help.
- **A deleted favorites list never gives its ID to the next one.** A list ID is the time in nanoseconds, and Windows' clock is coarse: a list made right after another was deleted could take the deleted list's ID, which the home screen, keeping its highlight by ID, could then find.
- **`go get -u` and `go mod tidy` can no longer break the build.** `github.com/enetx/utls` had a stale September 2025 tag, v1.8.1, that sorted above the real v1.0.x releases of November 2026 and imported an internal package of the upstream project; a tree that picked it stopped at `go run ./cmd/goanime` with "use of internal package … not allowed". The build no longer names `github.com/enetx` at all (see below), so that tag is out of reach, and a guard test fails if the old path comes back.

## Supply chain

- **The `github.com/enetx` account is gone from GitHub.** `github.com/enetx` and its `surf`, `g`, `utls` repositories answer 404; the Go proxy's last releases are from 2026-11-15 and 2026-11-16, and the Software Heritage archive found the repository on 2026-09-11 and not on 2026-11-19. Why is not known. GoAnime depends on `surf` (and through it on `utls`, `http`, `quic-go` and `g`) for its TLS-fingerprinted HTTP client, and the name is free for anyone to register: a version published under it would not be the author's.
- **GoAnime now builds against its own copies of those five modules**, public repositories at `github.com/alvarorichard/enetx-g`, `-utls`, `-http`, `-quic-go` and `-surf`, at the versions it already used (`g` v1.1.1, `utls` v1.0.10, `http` v1.0.49, `quic-go` v1.0.40, `surf` v1.0.256). In each, the first commit is the module zip as the Go proxy served it, unchanged (its checksum is in `FORK.md`), and the second only rewrites the Go import paths; `git diff HEAD~1` shows exactly that. They are copies, not GitHub forks: the upstream history is gone and the original licenses (MIT and BSD) are kept.
- **Nothing changes for users.** `go install github.com/alvarorichard/Goanime/v2/cmd/goanime@latest` works as before, and a checkout builds with an empty module cache both through the Go proxy and with `GOPROXY=direct`, which failed while the build still named the old repositories. `go.sum` is checked against the public checksum database.
- **A guard test (`internal/modguard`) fails if `github.com/enetx/` returns** in `go.mod`, `go.sum` or an import, whatever brings it back.

## Tested

Played in the app: the iCarly (2021) series from the results screen through TopCine, first episode (the results show the 2007 and 2021 series as separate rows, the Pluto TV copy on the 2007 row); a Pobreflix search from a fresh run, which finds iCarly; a search in the build made against the copies of the enetx modules, which gives the same results as before. The program was also built from an empty module cache through the Go proxy and with `GOPROXY=direct`. The new offline tests run over recorded pages; four mutation guards (the results grouping, the StartFlix years, the IMDb years, Pobreflix's rebuild) build code mutants with `go test -overlay` and require a guard test to fail on each.

## Known Limitations

- Everything listed under 2.0.2 and 2.0.1 still applies.
- The year given to a copy that names none is a rule, not a fact: it takes the original's. A catalog whose only copy of a title is the remake would show the original's year.
- "iCarly: A Reunião" (a TopCine movie) still does not play: TopCine gives its TMDB id, 1399732, and no database links it to an IMDb id, which the video panel needs.
- The Pobreflix sitemap fallback only knows the titles added in 2026; the site's own search covers the rest.
- The copies of the enetx modules are frozen at the versions GoAnime used and have no maintainer to take fixes from; the TLS fingerprints `surf` presents will age. Moving to the upstream `utls` with the standard `net/http` is the way out, and it is not part of this release.

---

# GoAnime Release Notes - Version 2.0.2

Release date: 2026-11-22

A hotfix for 2.0.1: four playback and input bugs that shipped in it, each found by playing real titles in the app the way a user would, and each fixed with offline tests and a guard of code mutants the tests must fail on. Nothing new is added. 33 files changed, +5,216 / −50 lines; 17 of those files are tests.

## Bug Fixes

- **The first menu no longer ignores keys in tmux, the Linux console or over SSH.** At start GoAnime asks the terminal for its background colour; a terminal that does not answer left that question's read running, and it took the next keys typed, so the first episode picker looked frozen. The read is now called off when the answer does not come, and waited for, so no key is taken.
- **Pluto TV films play whole and can be sought in.** Some titles (Jumper, Super, O Monge à Prova de Balas) were cut in a layout GoAnime did not read (`hls/video_<lang>_<n>/seg_NNNNN.ts`), and the closing 5-second ad bumper was played as the film. The title is now read in that layout too, and a clip that is a sliver of the playlist, or is named as an ad, is never taken for the title. In those titles each piece is a file whose clock restarts, so seeking froze the player; GoAnime now serves their segments from the local address, decrypted and with the pieces put on one timeline, and the seek works in mpv and in downloads. Titles already on one timeline still play straight from the CDN.
- **StartFlix, TopCine and Pobreflix titles on unnamed HLS hosts play.** Some titles (Oppenheimer, Jujutsu Kaisen) resolve to a host that serves its playlist at an address with no `.m3u8` and a token every rendition and segment must carry; mpv quit on them in a third of a second. GoAnime now relays such a playlist from a local address named as one, with every URI absolute and the token handed on, and the downloader gets the same address.
- **Goyabu episodes behind the anivideo player play.** When an episode's only player was `api.anivideo.net/videohls.php?d=…` (also what AnimeDrive falls back to), GoAnime handed mpv that wrapper, still HTML-escaped; the wrapper answers 404 for every file. The playlist in its `d` parameter is played instead, as AnimesDigital already did.

## Tested

Played in the app from search to seek (start, then seek to 50% and 90%): Pluto TV 18 of 18 titles; the movie sources 27 of 32 (the rest: a source's API down, a CDN too slow to start); the anime sources 39 of 42 (the rest: files the sources deleted).

## Dependencies

- `github.com/muesli/cancelreader` v0.2.2 is now a direct dependency (it was already an indirect one); it is what lets the terminal's colour question be called off.

## Known Limitations

- Everything listed under 2.0.1 still applies, including the Cloudflare Turnstile in front of most Pobreflix and TopCine dubs.

---

# GoAnime Release Notes - Version 2.0.1

Release date: 2026-11-20

## Highlights

- **186 commits since 2.0.0** (2026-10-28), by 4 contributors: 464 files changed, +115,061 / −3,256 lines. 260 of those files are tests; the new features each ship with unit, cascade and mutation tests (`go test -overlay`) that must fail on every mutant.
- **AnimesDigital plays again** (#229, #236). Its video host answered the playlist but refused every video piece unless the request carried the player's own `Referer`, so mpv opened, found nothing to play and closed (users could not watch Cyberpunk: Edgerunners season 2, among other titles). GoAnime now sends that Referer, checks the first piece of video before offering an episode, and falls back to the second player, or says the episode is offline, instead of handing mpv a dead address. It also follows the site's new player addresses (#237). All ten episodes of Cyberpunk: Edgerunners season 2 and of season 1 (subtitled and dubbed) were played live.
- **When mpv closes without loading the stream, you are told** (#229), and "Watch now" takes you back to the episode list instead of replaying the same dead address.
- **An episode that will not load plays from another source** (#229). When the source you picked cannot give a video, GoAnime looks for the same episode of the same title on the other anime sources and plays the first that has it. History and CONTINUE keep pointing at the title you chose.
- **Autocomplete in the search box**, with no key and no setup: titles appear as you type, with the rest of the best match as ghost text after the cursor.
- **A sources screen (`ctrl+s`)** turns each search source on or off and remembers the choice.
- **mpv loads your own configuration** (#228): `mpv.conf`, `input.conf`, scripts such as uosc and shaders apply again.
- **Pluto TV plays movies and series with no ad breaks.** It is free, needs no account or key, and `-d`/`-dm` download the same ad-free video.
- **Four new sources, Pluto TV, Pomfy, AnimesROLL and AnimesFHD** (the last one by @animesfhd, #232), and **Pobreflix plays again without a solver**: its RedeFlixApi player needs no Turnstile.
- **Diagnostics grew up**: `--debug` captures the machine, logs are redacted and safe to attach, `goanime logs` shows them in colour, and a panic saves a crash report.
- **Forget history** from the home screen and from the command line.
- **FAVORITES and your own lists**, like the "My List" of the streaming services: `ctrl+f` on a result marks the work, `ctrl+l` puts it in a list you named ("Weekend marathon"), and the FAVORITES tab beside MOVIES/TV shows your lists with their titles, number of titles and creation date. Coming back from a search reopens the tab and row you left.

## Features

### Playback

- **Another source plays the episode** (#229). When the source cannot give an episode's video (AnimeFire has stretches of instability), the same episode of the same title is looked for on the other anime sources and played from the first that has it. Only the video comes from there. A candidate is taken only when its title is the same title (a season marker keeps it another entry) and it lists the episode's number, because a wrong episode is worse than none. You leaving, or the program stopping, is not a source failing and tries nothing; sources turned off are not tried.
- **mpv loads your own configuration.** When GoAnime finds an mpv config (`mpv.conf`, `input.conf`, scripts, script-opts, shaders in `$MPV_HOME`, `$XDG_CONFIG_HOME/mpv`, `~/.config/mpv`, `~/.mpv` or `%APPDATA%\mpv`), it no longer starts mpv with `--no-config` (#228), so `mpv.conf`, `input.conf`, scripts such as uosc, script-opts and shaders in your mpv folder apply. The options GoAnime depends on (`keep-open`, `idle`, `loop-file`, `loop-playlist`, `resume-playback`) are fixed on the command line so the episode still ends and resumes correctly, and `--profile=fast` is no longer forced over your quality settings. Without a config the start is unchanged. `GOANIME_MPV_CONFIG=off` brings back the isolated `--no-config` start. See "Your mpv configuration" in the README.
- **Other mpv installations are tried when the one on PATH will not start** (#229). On Windows, PATH can find `WindowsApps\mpv.exe`, a Microsoft Store app alias that exits with status 1, before the mpv the installer puts in `{app}\bin`. GoAnime now lists every mpv it can find, tries them in turn and remembers the one that came up. An mpv that exits with status 1 is tried once more with only the options playback needs (no `--vo`, `--hwdec`, `--profile`, cache sizes or shaders). If none works, the error is the first mpv's own, with what the others said and, for a Store alias, how to turn it off.
- **mpv's startup log is kept**, so an early exit says why, and `--debug` logs everything about the launch.

### Search

- **Your own lists.** `ctrl+l` on a result opens "Add to a list": "+ Create a new list" first, then every list with its count and a mark where the work already is; `enter` adds or takes it off and the screen stays open, `esc` closes. Names are trimmed, at most 40 characters, unique ignoring case and accents, and "Favorites" is reserved; up to 50 lists of 500 titles. The FAVORITES tab opens at the lists (`n` makes one, `enter` opens it, `r` renames, `x` deletes after a y/n question that says the titles stay available, a panel lists the titles on wide terminals); inside a list the titles scroll and filter without regard to accents, `x` takes a title off, `X` empties it, `esc` goes back. Errors about the file are written in plain words ("GoAnime could not save your lists: it is not allowed to write to its data folder"). The file keeps one more key, `lists`, beside `entries` (the Favorites), so files from before still load. The packages are `internal/favorites` (store) and, on the screens, `internal/tui`.
- **FAVORITES.** `ctrl+f` on a result adds the highlighted work to FAVORITES or takes it off (a star marks it on the row and in the details, at any terminal width). A work is one favorite whatever the source; the version you had chosen is remembered. The search home gets a FAVORITES list between CONTINUE and RECENT, eight rows with a "+N more" line, shown from the first launch with a hint when it is empty, and a FAVORITES tab beside MOVIES/TV that lists them all (it scrolls, and typing filters by title, year, type or source; nothing is searched on that tab until one is opened): `enter` searches the title in every scope (so a movie found from the PT-BR tab still turns up), `x` removes a row and `X` clears the list after a y/n question. It is stored in `favorites.json` beside the watch history, written atomically, a damaged file is moved aside (`favorites.json.corrupt.<time>`) instead of blocking the feature, a file from a newer GoAnime is never rewritten, and it needs neither SQLite nor CGO, so it works on every platform. The package is `internal/favorites`.
- **Autocomplete in the search box.** Pause while typing and up to six titles appear under the box, anime, movies and series, each with its kind and year (`Anime · 2002`). Like a code editor, the rest of the best match also shows as dim inline text after the cursor (type `nar` and see `uto` ghosted); it follows the highlighted row. `↑`/`↓` pick one and `enter` searches it, `→` at the end of the text accepts the inline completion without searching, `esc` closes the list (a second `esc` clears the box). The list follows the scope tab: PT-BR and ENGLISH suggest anime, MOVIES/TV suggests movies and series. It needs no key or setup: anime come from Kitsu (which matches partial words) and movies and series from IMDb's public suggestion feed. Lookups wait 180 ms after the last key, a newer keystroke cancels the one in flight so an old answer never shows under new text, answers are cached for ten minutes, and when a provider is down the other still answers; when both are, the box simply works without suggestions. The engine is `internal/suggest`.
- **A sources screen on `ctrl+s`.** A checklist on the search home (`space`/`enter` flips, `esc` closes) saves each choice to `<config>/goanime/sources.json` at once and updates the header. It is a search choice only, so history from a source switched off still opens. Precedence: `GOANIME_DISABLED_SOURCES`, `GOANIME_ENABLED_SOURCES`, the saved choice, the source's default. Sources locked by the environment stay listed.
- **Forget history.** On the search home, `x` now removes a row of RECENT as well as CONTINUE, and `X` clears the whole list the highlighted row is in, after a y/n question; a removal that fails keeps the rows and says why. From the command line, `--clear-continue`, `--clear-recent` and `--clear-history` empty the lists and exit. They ask first, and with no terminal to ask on they clear nothing unless `--yes` (or `-y`) is given. Removing a show from CONTINUE now removes every episode of it; before, the show came back with an older episode.

### Diagnostics

- **`--debug` captures the machine, not just the run.** The log opens with an environment report: OS, distribution, kernel, memory, terminal and colour support, locale, every `GOANIME_*` variable and proxy, the versions of mpv, yt-dlp, ffmpeg and ffprobe, which sources are on and why one is off, and whether cfsolve is installed. In the background it then asks each provider's homepage how it answers (`ok`, `challenge`, `blocked`, `down`, `slow`, `dns`, `refused`, `tls`, and `moved_to=` when a site changed domain). See [docs/DIAGNOSTICS.md](docs/DIAGNOSTICS.md).
- **Logs are safe to attach as they are.** Everything written to the log file passes one filter that removes credentials in URLs and headers, secret-named parameters and fields (`token`, `signature`, `ticket`, `password`, `clearance`, ...), the RedeFlix one-time tickets, JSON web tokens and your home folder.
- **A more professional log.** Each run has a session id, the file says it is safe to share, ends with a one-line summary (duration, warnings, errors), names the code that logged each line instead of the logger's own file, and only the newest 30 session logs are kept.
- **Log lines are the time and the message.** No `GoAnime:` (the file is all GoAnime's), no `<file:line>` tag and no `DEBUG` label on every line; only `INFO`, `WARN` and `ERROR` are labelled. `GOANIME_LOG_SOURCE=1` brings the source location back for development. The file holds plain text, with no colour escape codes, and the per-second answers mpv gives to status queries are no longer logged.
- **`goanime logs` shows the debug log in colour.** `goanime logs` prints the newest log in the interface's colours, `-f` follows it live (and moves to the new session when `goanime --debug` is started again), `-n N` shows the last N lines, and a file name picks another. The file stays plain text; the colour is added at display and never changes a character. Piped, with `NO_COLOR` or `--plain`, it prints the text as it is.
- **Crash reports.** A panic saves `crash_<date>_<time>_<id>.log` (the panic, the stack and the environment) whether or not `--debug` was on, and prints its path. The newest 10 are kept.
- **The debug screen follows the new design.** The `--debug` notice is a paper panel with the crimson shadow, and the console log levels use the site's palette (crimson `INFO`, an inverted `WARN` badge, a crimson `ERROR` block) instead of the library's cyan, yellow, pink and violet.
- **cfsolve says how to fix a binary/profile mismatch** instead of failing with a bare error.

### Sources

- **New source: Pluto TV** (`goanime --source plutotv "death note"`), the free on-demand catalog, as an ad-free movie and series source. It is read through the same keyless JSON the website uses (no account, no key); what it lists depends on the country you connect from, and `--debug` names the session's country when a search comes back empty. Movies play at once and a series asks for the season first. The service cuts each title into pieces with ad breaks between them; GoAnime plays the title's own uninterrupted playlist taken from the same place, so there are no breaks, and `-d`/`-dm` download that playlist (`goanime -dm --source plutotv --type tv "Show" 1 3` for season 1, episode 3; `-r` for a range, `-a` for every season). One of the service's CDNs refuses the playlist at its own URL, so the playlist is handed to mpv and the downloader from a local address (`http://127.0.0.1:<port>/plutotv/...`) while the video still comes straight from the CDN; when the CDN refuses it, the title is read out of the stitched playlist (its ranges only, same quality, no ads), and a title that cannot be read that way plays the service's own playlist with its breaks rather than not at all. Titles protected by a DRM key system are refused with a message, and live channels are not offered. `--quality` picks the rung. Pluto TV is searched on the ALL, PT-BR, ENGLISH and MOVIES/TV tabs; the ENGLISH tab has its own `english` selector (HiAnime and Pluto TV) and `--source hianime` is still HiAnime alone. Tested with a mock service, real-response regression fixtures and about 140 code mutants that the tests must fail on.
- **New source: AnimesFHD** (`animesfhd.net`) as a PT-BR anime source, including movies, with subtitled and dubbed season/audio versions, paginated episodes and native MP4/HLS playback through its public JSON API (#232, by @animesfhd).
- **New source: Pomfy** (`pomfy.my`), the movie/TV catalog keyed by TMDB id. Search matches names through TMDB's multi search, with the user's `TMDB_API_KEY` when set and without any key on the public key pool the site itself ships in its browser bundle (rotated like the site does), filtered by the catalog's membership, so a title that is not there never shows. A bare TMDB id answers keyless from the site's own SSR payloads. Movies resolve to one episode; series list their seasons through the shared picker with per-episode availability read from the site's keyless season API (`api.pomfy.stream/api/tmdb-season`, names included).
- **Pomfy plays the Byse player with its proof-of-work captcha.** The partner player's flow (`/embed/details`, `/embed/captcha`, `/embed/captcha/verify` with a browser-style fingerprint, then `/embed/playback` under an `X-Captcha-Token`) is reproduced in Go, including the ChaCha-derived custom hash the bundle uses (locked to the original JavaScript with reference vectors in tests). The answers come back AES-256-GCM sealed with thirty key parts; version `v` selects parts `v` and `31-v` exactly as the bundle's `reorderKeyParts` does. Typical solve: sub-second at the difficulty 16-18 the server hands out. The resolved stream is the HLS master on the Byse edge; series episodes spell their audio language in the path (`lang/por`), which is passed to mpv as the audio preference.
- **New source: AnimesROLL** (`anroll.io`) as a PT-BR anime source, subtitled and dubbed. It plays HLS streams whose segments are wrapped in a 1x1 PNG (sometimes XOR-masked) and Blogger MP4s, and the HLS downloader strips the envelope before joining the segments. Referer and Origin are cleared before each stream resolution, so one source's headers never reach another CDN.
- **Pobreflix plays its RedeFlixApi player without cfsolve.** On 2026-11-02 the site began listing `redeflixapi.bar` players, which have no Turnstile: the page hands out a ticket that the player's own script trades in two POSTs (`playback-resolve.php`, then `playerkys/source.php`) for the media URL. GoAnime now does the same, sending the player's own origin and never another site's, and the title plays with no solver installed. The Turnstile player and the cfsolve path are unchanged and are tried when the page is in the old format. `GOANIME_POBREFLIX_OPEN_PLAYER_HOSTS` adds hosts that serve this player when the site moves it. The client also follows the catalog's redirect to its current mirror domain (`pobreflixtv.christmas` now) instead of paying a hop on every request.
- **Pobreflix plays its Turnstile-gated player.** The pages Pobreflix lists for movies and episodes no longer have to fall back to the StartFlix panel: GoAnime solves the widget with cfsolve, exchanges the token for the page proof, and plays the source behind it with the proof-bearing page as `Referer`. The dubbed version plays through the same gate. A title whose embedded MP4 already carries the wanted audio still plays directly. Without cfsolve nothing changes: gated titles keep the panel fallback and its explanation. `GOANIME_POBREFLIX_PLAYER_URL` repoints the player host without a release.
- **Goyabu clears its Cloudflare gate with the optional cfsolve tool**, a browserless solver, so GoAnime stays browser-free. The binary is found through `GOANIME_CFSOLVE_BIN`, next to goanime, the config folder or PATH; when none is installed, the build pinned in `cfsolve.lock` is fetched in the background from GoAnime's releases, and only after its checksums carry a minisign signature by the key the updater trusts. Every failure is silent: Goyabu just stays out of the search, and a failed attempt is not retried for 24 hours. Goyabu searches by default exactly when a solver is registered. The Windows solver ships with each release. See [docs/CFSOLVE.md](docs/CFSOLVE.md).

### Library

- **`pkg/goanime` covers every source.** `types.Source` gains Goyabu, HiAnime, StartFlix, TopCine, AnimesDigital, AnimeDrive, Pobreflix, AnimesROLL and Pomfy beside AnimeFire, and `types.Sources()` lists them. All can be searched; episode lists and stream URLs work for the anime sources and StartFlix (`Source.SupportsEpisodes()`, the list `GetAvailableSources` returns), while TopCine, Pobreflix and Pomfy answer `goanime.ErrEpisodesUnsupported` until they get the same treatment. `ParseSource` accepts each name `Source.String()` returns. `SourceAnimeFire` keeps value 0 and new values are only appended, so a stored `Source` keeps its meaning.
- **Movies and series through the library, no menus.** For a catalogue source (StartFlix first, `Source.IsCatalog()`), `GetSeasons` lists a series' seasons with their audios, `GetSeasonEpisodes(anime, season, audio)` lists one, a movie is its one episode, and `StreamOptions.Audio` picks Dublado or Legendado. A season or audio that does not exist is `ErrSeasonNotFound` or `ErrAudioUnavailable` and says what does; the other audio is never played in its place. Built on a new optional `CatalogScraper` capability, so the CLI's pickers are untouched. When the panel's servers fail or only play the other audio, a Legendado request is retried on the vidsrc fallback by the title's ids (never for Dublado, which that fallback cannot serve, and never for a series episode without its season and number, which it would read as the Pilot). `types.Episode` gains `Season` and `Audio`.

## Bug Fixes

### Sources and search

- Fix AnimesDigital episodes that never played (#229): the video host returns 403 for every video piece unless the `Referer` is `https://api.anivideo.net/`, while the playlist itself still loads, so the old check passed and mpv closed. The Referer now travels from the client to mpv, the check requests the first video piece the way the player will (following a master playlist to its variant), and an episode whose pieces are refused falls back to the second (Blogger) player or is reported as offline. Covered by offline tests with a host that checks the Referer, a guard of 11 mutants, and an opt-in live test (`GOANIME_LIVE=1`) over the reported titles.
- Fix AnimesDigital after the site moved its players (#237): player 1 is now a page at `api.anivideo.net/cdn/v1.<token>` that sets the player up with the playlist and answers 403 unless the episode is its `Referer`, and older episodes' player 2 became a ROT13-scrambled, four-part address. Both are read, the old address keeps working, and when the page names no playlist the second player is used. Covered by offline tests with a host that checks the Referer and a guard of mutants.
- Fix `-dm --source <movie or TV source>` searching every movie and TV source: it searches only the one you named.
- Fix backing out of the no-results screen: it returns to the search home.
- Fix `esc` in the AnimesDigital Subtitled/Dubbed picker choosing Subtitled: it goes back to the search now.
- Fix AnimesDigital episodes answered with a dead playlist (HTTP 520) leaving no way to play them (#236): the second player is tried first.
- Fix Pobreflix after the site moved to `pobreflixtvfree.cv` and was rebuilt (2026-11-14): the old hosts redirect every path to the new home page, so title pages no longer opened ("title page has no video mount") even though search still answered. GoAnime now searches `/api/busca`, reads the new movie, series and episode pages, takes the episode list from the series page and plays the RedeFlixApi player, with no solver. The daily Source Health run now opens a title and plays a movie and an episode, so a break like this shows up as a red run instead of a green search.
- Fix Pobreflix movies whose catalog entry points at a dead `/api/player?id=<tmdb>` endpoint: the player page is rebuilt from the TMDB id instead of failing the title.
- Fix Pobreflix listing a gated movie as having no playable episode, and preferring the panel when the wanted audio had no direct file.
- Fix Pobreflix's player host refusing the shared Chrome TLS fingerprint with a bare HTTP 500: the gate's requests run on netx's plain SSRF-safe transport (measured against the live host, the same headers answer 200 there).
- Fix Pomfy's proof-of-work deadline, which is now checked after every candidate.
- Fix backing out of a title showing a different list: it now shows the results of the search that found it (#229).
- Fix an episode that did not load leaving no explanation: the list it returns to now says why (#229).

### Player and downloads

- Fix a title of one item (a movie, a one-episode season) playing without its episodes screen, which left its download and option keys out of reach: the screen opens first, and CONTINUE still resumes directly. Range and download-all are not offered for one item.
- Fix mpv closing without loading the stream going unnoticed for 45 seconds (#229): the player is seen to be gone, the notice says the stream did not load and why, and Windows' pipe errors ("The system cannot find the file specified.", "The pipe is being closed.") count as a dead mpv like the Unix ones.
- Fix a failed yt-dlp install panicking: it is an error now.
- Fix the Blogger chunk download retrying forever.
- Fix a data race in the mpv launcher, which read mpv's stderr from a buffer while `os/exec` was still copying into it; the buffer is locked now, and a test with a noisy mpv reproduces the race on the old code under `-race`.
- Fix `go run cmd/goanime/main.go` no longer building: `main.go` is self-contained again.

## Improvements

### Architecture

- **Every provider returns a `Stream`** instead of writing playback state: StartFlix, TopCine, Pobreflix, HiAnime, AnimesROLL, AnimeDrive, AnimeFire, Goyabu and AnimesDigital. The playback context is handed over in one place, and batch downloads take theirs from the `Stream`.
- **The player is split into engines**: yt-dlp (`ytdlpdl`) and ranged downloads (`rangedl`, one parallel driver for HTTP and Blogger, with the size probe moved out of `player`) are packages of their own. Download routing, the stream fallback chain, the resume decision, subtitle muxing and the menus are pure functions or sit behind injectable seams.

### Tests and CI

- The playback, downloader and player loops run over injectable environments and are covered, including the batch pipeline and the progress screen.
- Mutation tests (`go test -overlay`) guard the fallback, the sources screen, the mpv launcher and forget history; each puts back one way the code can fail and requires the tests to fail against it. Forget history alone has 88 mutants.
- CI runs the mutation guards in a job of their own beside the tests, warms the race build cache before them, and gives the race run 25 minutes. Tests keep the stand-in mpv's temp files out of the shared temp dir, and the Windows runs skip what needs the stand-in mpv or file permissions.
- golangci-lint now gates function size and enables strict errcheck.

### Documentation

- New [docs/SOURCES.md](docs/SOURCES.md) with each source's information and usage; both READMEs are updated (mpv configuration, forget history, sources screen).
- `docs/CFSOLVE.md` covers the Pobreflix Turnstile flow and its live test, and both READMEs describe cfsolve as the solver for Goyabu and Pobreflix.
- Emojis left the changelog and `ADDING_A_SOURCE.md`.

## Thanks and New Contributors

- **Welcome, @animesfhd!** Your first contribution, **AnimesFHD** (#232), is in this release: a whole PT-BR anime source with subtitled and dubbed versions, movies, paginated episodes and native MP4/HLS playback, with the follow-up fixes for `--audio`, movies in CONTINUE and mpv's User-Agent. Thank you for the time and care.
- Thanks to @william-navarro for **AnimesROLL** (#225) and, earlier, **AnimesDigital** (#211), and to everyone who reported playback problems on #229, #236 and #237 and on Discord: the AnimesDigital fix above comes from those reports.

## Dependencies

**Direct dependencies:**

| Module | From | To |
|---|---|---|
| `charm.land/bubbletea/v2` | `v2.1.0` | `v2.1.1` |
| `charm.land/lipgloss/v2` | `v2.0.6` | `v2.1.1` |
| `github.com/PuerkitoBio/goquery` | `v1.13.0` | `v1.14.0` |
| `github.com/enetx/surf` | `v1.0.206` | `v1.0.256` |
| `github.com/mattn/go-sqlite3` | `v1.14.52` | `v1.14.53` |
| `github.com/charmbracelet/x/ansi` | `v0.11.9` | `v0.11.10` |
| `github.com/charmbracelet/x/term` | indirect | direct, `v0.2.2` |
| `golang.org/x/crypto`, `net`, `sys`, `term`, `text` | `v0.58.0`, `v0.62.0`, `v0.49.0`, `v0.47.0`, `v0.43.0` | `v0.59.0`, `v0.63.0`, `v0.50.0`, `v0.48.0`, `v0.44.0` |

**Notable indirect updates:** `enetx/http` `v1.0.29` → `v1.0.49`, `enetx/utls` `v1.0.10` and `enetx/quic-go` `v1.0.40` (the surf stack replaces `quic-go/quic-go`, `enetx/http2` and `enetx/http3`), `andybalholm/brotli` `v1.2.7` → `v1.3.0`, `xo/terminfo` `v1.2.0` → `v1.3.1`, `stretchr/objx` `v0.5.3` → `v0.8.0`, `go.yaml.in/yaml/v3` `v3.0.5` → `v3.0.6`.

**Watch list:**

- `charm.land/bubbletea/v2` stays on `v2.1.1`: `v2.1.2` hangs on Windows when there is no console (the spinner blocks closing the console input), which timed out `appflow` and `download` in CI.
- `enetx/utls` stays on `v1.0.10`, the version surf asks for: `v1.8.1` imports another module's internal package and does not build.
- cfsolve is pinned to `06d58d64` in `cfsolve.lock`.

---

## Environment Variables & Flags

New in this release:

| Variable / Flag | Effect |
|---|---|
| `GOANIME_MPV_CONFIG=off` | Start mpv with `--no-config` even when you have an mpv config |
| `GOANIME_POBREFLIX_PLAYER_URL` | Repoint the Pobreflix player host |
| `GOANIME_POBREFLIX_OPEN_PLAYER_HOSTS` | Hosts that serve the RedeFlixApi player |
| `GOANIME_CFSOLVE_BIN` | Path to the cfsolve binary |
| `GOANIME_LOG_SOURCE=1` | Put the `<file:line>` tag back in log lines |
| `TMDB_API_KEY` | Optional; Pomfy search uses it instead of the public key pool |
| `--clear-continue`, `--clear-recent`, `--clear-history` | Empty the lists and exit (asks first) |
| `--yes`, `-y` | Answer the clear question, so it works without a terminal |
| `goanime logs [-f] [-n N] [file]` | Show the debug log in colour |

---

# GoAnime Release Notes - Version 2.0.0

Release date: 2026-10-28

## Highlights

- **157 commits since 1.8.7** (2026-09-14), by 6 contributors: 613 files changed, +75,280 / −31,255 lines. 331 of those files are tests: the unit, cascade and mutation tests added around each source are what let this many providers move at once.
- **StartFlix replaces SuperFlix, and GoAnime ships no browser anymore.** SuperFlix and its Playwright/Cloudflare-bypass stack are gone (`playwright-go` left `go.mod`). Movies and TV now come from StartFlix, TopCine and Pobreflix over plain HTTP, with an id-keyed vidsrc/2Embed fallback for titles whose panel players are dead.
- **Four new sources**: TopCine, Pobreflix, AnimeDrive and AnimesDigital, and **HiAnime replaces the dead anidb.app**. AnimeFire is read through its JSON API. Goyabu is opt-in while Cloudflare gates it.
- **Updates are verified**: `--update` checks every download against the release's SHA-256 manifest, and the manifest itself is **signed with minisign** (the public key is embedded in the binary), so a compromised release cannot swap a binary and its checksum together. A build with no key refuses every update.
- **Windows is a first-class platform**: standalone launches reopen in Windows Terminal (installed or unpacked from a copy embedded in the exe when missing), the installer is per-user and needs no administrator, the exe has a real icon, and Japanese glosses render without boxes.
- **Pobreflix survives its own redesign**: on 2026-10-27 every page started pointing at a Turnstile-gated player. GoAnime no longer hands that challenge page to mpv; it takes the fallbacks and says why the Portuguese dub cannot play.
- **New terminal identity**: the TUI, downloads and upscales draw the goanime.online look; the details panel fills from what each source reports.
- **The module is now `github.com/alvarorichard/Goanime/v2`** (see *Breaking Changes*).

## Breaking Changes

- **The Go module path is now `github.com/alvarorichard/Goanime/v2`.** Go requires the `/v2` suffix for a v2 module, so a `v2.0.0` tag without it would break `go install` and leave `@latest` on 1.8.7. Library users must update imports from `github.com/alvarorichard/Goanime/pkg/goanime` to `github.com/alvarorichard/Goanime/v2/pkg/goanime`, and source installs become `go install github.com/alvarorichard/Goanime/v2/cmd/goanime@latest`. The v1 module stays available at the old path for existing consumers.
- **SuperFlix was removed.** `--source superflix`, `--sf-window`, `--sf-offscreen` and the `GOANIME_SF_*` variables no longer exist. Use `--source startflix`, `topcine` or `pobreflix`, or `--source movietv` for all movie/TV sources.
- **anidb.app was replaced by HiAnime.** `--source anidb` is still accepted and means HiAnime; `GOANIME_ANIDB_LANG` is replaced by `GOANIME_HIANIME_AUDIO`.
- **Goyabu is off by default.** Its Cloudflare gate cannot be passed without a browser; `GOANIME_ENABLED_SOURCES=goyabu` turns it on where Cloudflare does not challenge.
- **`--update` refuses a release it cannot verify**: a release without `checksums-sha256.txt` and its `.minisig` signature is not installed.

## Features

### Sources

- **StartFlix** (`startflix.biz`) is the movie/TV source, replacing SuperFlix. Its panel plays Byse/Filemoon hosts over plain HTTP; downloads are named after the official English title, found keylessly; the best quality on offer is always picked; dead movie panels are tracked and filtered from later searches.
- **Abyss playback through a local stream proxy**, with chunked fetching, a shared part cache with per-reader read-ahead, stale-fetch cancellation, and recovery of truncated file tails (a movie no longer stalls at 99%).
- **TopCine** (`topcine3.site`) is a movie/TV source next to StartFlix, played through the panel by TMDB/IMDb id.
- **Pobreflix** (`pobreflixtv.gay`): search asks the site's `/api` catalog first (the real name and slug) and falls back to the sitemap corpus. Current `/filme/`, `/serie/` and `/assistir/` pages are read from their embedded JSON, and playback picks the embedded public MP4 server by audio, quality and resolution when the page offers one. `GOANIME_POBREFLIX_URL` repoints the catalog without a release.
- **AnimeDrive** (#212, by @Reennaan): search, episodes, block-based servers, quality order and an availability probe, enabled by default. `GOANIME_ANIMEDRIVE_URL` points it at a reachable mirror.
- **AnimesDigital** (`animesdigital.org`, #211, by @william-navarro) as a PT-BR anime source. `GOANIME_ANIMESDIGITAL_URL` overrides the host.
- **HiAnime** (`hianime.at`) replaces anidb.app, which went to a site-wide 503.
- **AnimeFire** is read through its JSON API, fMP4 downloads work, episodes are numbered across seasons, and the CDN playlist is checked before a stream is handed over, so a title the CDN no longer serves is reported as offline instead of failing inside mpv.
- **Fallbacks for dead panels**: an id-keyed vidsrc.sh source and a 2Embed (`vidsrc.buzz`) chain save movies whose panel hosts no longer answer (Todo Poderoso 2003 plays this way). The user is asked before the original audio replaces a Portuguese dub, with the reason.
- **Goyabu** clears Cloudflare with a shared browser where it can, and is parked off by default until the gate can be passed without one.
- **Source health** runs every source daily, including Pobreflix and a canary that reports when its player stops being gated.

### Search

- **Results are ranked by relevance** instead of provider order, and panel hosts that need it fall back to yt-dlp.
- **Provider timeouts are race-safe** (#215, by @Dhekki and #219, by @Vittuu): a parent deadline finalizes pending providers without tripping the circuit breaker, cancellation errors survive, and AnimeDrive honors the caller's deadline.
- **A failed search says what failed**, not "no anime found"; a query with no hit is an empty result, not an error.
- **The user returns to the results** when a title lists no episodes.

### Updates and distribution

- **Checksum verification**: `--update` checks every download against `checksums-sha256.txt` before anything is installed, and before a Windows zip is extracted.
- **Signed manifest**: the manifest carries a minisign signature made with an offline key; the updater verifies it against the key embedded in the binary before reading a single checksum, and fails closed. Release assets are signed by the `release` job after a reviewer approves it.
- **Recoverable Windows updates and a per-user installer**: `%LOCALAPPDATA%\Programs\GoAnime`, no administrator, `PATH` only for the user; the backup is kept until the new binary has actually started.
- **Release and AUR publishing run in a protected `release` environment**, and the Linux runners are pinned to `ubuntu-24.04`.

### Playback and downloads

- **mpv prefers `gpu-next`** with per-OS fallbacks, and Anime4K upscaling gets the same video-output fallbacks.
- **Every source's subtitles reach mpv.**
- **HLS**: references resolve per RFC 3986 and AES-128 segments are decrypted; the direct HTTP downloader never saves a playlist or a web page as a video; proxied files stay alive through a whole batch.
- **Movie playback no longer waits on Jikan**, and StartFlix titles stay away from AniList on play and download.
- **`GetAnimeSeason`** retrieves the current anime season.

### Terminal UI

- **The goanime.online identity** in the terminal: menus, downloads and upscales, and a details panel filled from what the sources report.
- **Japanese glosses render on Linux** with a font-coverage probe and advice when no CJK font is installed.

### Windows

#### Windows Terminal by default

- **A standalone launch reopens in Windows Terminal**: a double-click, Start menu entry or desktop shortcut that lands in a classic conhost now hands the same executable, arguments and working directory to `wt.exe -w -1 new-tab`. The TUI gets color, UTF-8 and font fallback instead of degrading to ASCII. The decision is narrow on purpose: only a classic console window (not a ConPTY host such as Windows Terminal, VS Code or WezTerm) with GoAnime as its sole attached process. A shell keeps its console, because the user already picked a terminal; pipes, CI and scripts stay headless.
- **A missing Windows Terminal installs itself once**: `winget install --id Microsoft.WindowsTerminal` runs per user and streams its progress, then GoAnime waits for the `wt.exe` app execution alias and reopens. An elevated launch skips winget (a setup started as administrator could land the Store package in another account) but still unpacks the private copy, which needs no privileges. A disabled alias is detected instead of reinstalling on every launch, and a missing `winget` falls back to the official unpackaged x64 Windows Terminal build **embedded in `goanime.exe`** (12.1 MB, SHA-256 pinned and test-enforced), unpacked into `%LOCALAPPDATA%\GoAnime\WindowsTerminal`. That is what makes the handoff work in Windows Sandbox without winget and without network access; other architectures, or a failed extraction, fall back to downloading the official archive. Without any usable copy, GoAnime stays in conhost.
- **The installer launches GoAnime as the original user**: the postinstall entry uses `runasoriginaluser` instead of `shellexec`, so the app does not inherit setup's elevated token and its private terminal copy lands in the profile of the user who ran the installer.
- **Arguments survive the handoff**: `--` keeps option-like GoAnime arguments (`--debug`, `--update`, `-h`) out of wt's parser, and literal semicolons are escaped because wt reads them as command separators even after `--`.
- **`GOANIME_TERMINAL=conhost` opts out**, documented in both READMEs. Receipt: `wt.exe -w -1 new-tab -d <dir> -- goanime.exe` put the process under `WindowsTerminal.exe` on 1.25.2733.0, and the decision table is pinned by tests.

#### A real Windows icon

- **The installed program wears the dragon**: a multi-size `docs/assets/logo.ico` (16, 20, 24, 32, 48, 64, 128, 256 — LANCZOS from the transparent profile-dragon art at 2048) is linked into `goanime.exe` through a committed `cmd/goanime/rsrc_windows_amd64.syso`. Explorer, the taskbar and shortcuts now show the crimson sail instead of the blank generic square; the silhouette was chosen because it reads on dark and light desktops alike, down to 16 px, in the console's near-black + crimson identity.
- **The embedding cannot break the other platforms**: the `.syso` carries the `_windows_amd64` suffix, so `go build` links it only for windows/amd64; linux/darwin/freebsd builds of `cmd/goanime` and per-GOOS `go vet` run green with the file in-tree (machine-checked). Regenerating uses only Pillow: `go run github.com/akavel/rsrc@v0.10.2 -ico docs/assets/logo.ico -o cmd/goanime/rsrc_windows_amd64.syso`.
- **The Inno Setup installer wears it too**: `build/install.iss` compiles with `SetupIconFile=..\docs\assets\logo.ico` (was commented out — installers used to ship with Inno's generic icon), and the desktop-shortcut task is checked by default so the dragon lands at desktop install time; shortcuts and the uninstall entry already inherit the exe's embedded icon. Receipt: compiled locally with Inno 7.1.0, `ExtractAssociatedIcon` pulled the dragon out of the resulting `GoAnime-Installer-1.8.7.exe`.

#### Console typography

- **CJK renders without boxes everywhere**: Japanese glosses (音声, 続き, 最近…) now go through a font-coverage probe. On a Windows console whose fonts lack Japanese — Windows Sandbox ships none — GoAnime installs an embedded `GoAnime Glyphs` subset of Noto Sans Mono CJK JP into the user's font set and re-checks at the next launch; nothing degrades into tofu boxes.
- **Decorative glyphs degrade to ASCII**: the `❯` prompt, `▶` cursor, `✓`/`◐`/`●` marks, `⁖` and the braille halftone/spinner are now drawn only when the console font verifiably covers them (probed through the console's own font and, under Windows Terminal, any installed face); otherwise their ASCII pair (`> x o -`, `= -`) takes over. Strings with no verifiable font draw nothing but ASCII.
- **UTF-8 consoles**: GoAnime sets the output code page to 65001 in classic Windows consoles (restoring it on exit), so UTF-8 status lines decode as written regardless of the host's legacy code page.
- **Every emoji left the source code**: update prompts, warning messages (warning prefixes are now plain wording), audio picker labels, perf-report headers and ratings (star ratings now read `8.7/10`) are emoji-free. Scraper-title sanitization still strips the web's emoji source tags — the regexes spell them by code point (`\x{1F525}`) so no emoji glyph appears in the tree.
- **A rework-proofing scan** (`TestGlyphFontCoversEveryDecorativeGlyph`) fails the build when any future string literal carries a console glyph outside the safe classes (ASCII, latin-1, cp1252 extras, WGL4 shapes, basic arrows) without registering the rune and its ASCII fallback in `flavorRunes`.

#### The font actually installs

- **The install had two bugs and never landed a glyph on Windows**: `AddFontResourceW` was sought in `kernel32.dll` (it lives in `gdi32.dll`), so the first real install panicked instead of installing; and the embedded subset carried **CFF2 outlines**, which the classic font loader refuses — the file was written, the load returned 0, every gloss stayed a box. The font is rebuilt as TrueType (`fonts/build.py` against `NotoSansMonoCJKjp-VF.ttf`): glyf outlines load everywhere.
- **The install verifies itself on the machine**: after loading, gdi must map every Japanese probe glyph (ゴ ー 検) or the note owns up ("did not answer this session") instead of promising glyphs that will not draw. A verified install says so.
- **The install runs unless a Japanese face is already accounted for** — missing *or* unknown probe answers trigger it in both ConPTY hosts and classic consoles; pending/present never reinstall, so there is exactly one install across sessions.
- **The note is not debug gossip**: the install result, or the reason the glosses stay hidden, prints via the info logger in any mode (a copy still lands in the file log under `--debug`).
- **The guarantee runs at startup, not by handler courtesy**: `cmd/goanime/main.go` calls `tui.EnsureJapaneseDetected()` right after the flags parse — help and version stay silent, plain mode probes nothing — and a meta guard fails when that call disappears. On this machine the external GDI receipt answered `DRAWN DRAWN DRAWN` for the installed face while Consolas and a nonexistent family answer `ABSENT ABSENT ABSENT` — the coverage probe discriminates.
- **Machine-verified tests**: the Windows install tests run for real in a scratch per-user folder (`LOCALAPPDATA` pointed at a temp dir, registry writes off) — both files land, the freshly loaded face draws ゴ ー 検, a second install changes nothing, the HKCU font registry is never touched by a test, and `TestEveryFontProcLivesInItsDll` pins every font proc to the DLL it is declared in.

## Bug Fixes

### Sources and search

- Fix a malformed Byse record crashing the whole process (StartFlix).
- Fix Pobreflix handing a Turnstile-gated player page to mpv as if it were a file, and its episode pages failing to decode after the episode id became a string (2026-10-27).
- Fix Pobreflix search failing with "sitemap shards produced no catalog entries" when the sitemaps began listing pages without `.html`.
- Fix the StartFlix panel reading a single player from a script, and AnimeDrive search ignoring context cancellation.
- Fix an SSRF gap: the dial IP is checked before connecting, and link-local addresses are blocked.
- Fix a search query being slugged into a miss, and a miss being reported as a failure.

### Terminal and platform

- Fix the OSC 11 theme probe eating early keystrokes on Windows, and add fail-fast TTY checks so headless runs never block.
- Fix the home directory resolving differently across the player: `HOME` is used everywhere.
- Fix the `-o` help text pointing outside the home folder, and make the help list every flag with what it does.
- Fix Windows font probing: typed Win32 bindings, and a partial glyph answer fails closed.

## Improvements

### Security

- Go `1.27.1` → **`1.27.3`** (a security upgrade), gosec pinned to a commit that reads Go 1.27 export data, and the CI gates (gosec, govulncheck, CodeQL, golangci-lint `v2.14.0`) cleaned of existing findings.
- The SSRF guard checks the resolved IP, not just the host name.
- The release workflow signs and verifies the manifest before publishing, and refuses to publish when the signing key does not match the one embedded in the binary.

### Documentation and tooling

- README rewritten (and a demo recorded from public-domain films), plus a contributing guide, pull request template, bug-report and feature-request forms, and corrected build, update, scraping, library and diagnostics guides.
- `docs/RELEASE_READINESS.md` records the release audit and the zero-cost distribution plan.
- Removed unused CircleCI, Codacy and VS Code configs.

### Tests

- Cascade tests (one stage per hop, stopping at the first broken one) and mutation tests (`go test -overlay`, so no file is touched) guard the audio, Pobreflix and sitemap fixes: each puts back one way the bug can return and requires the guard tests to fail against it.
- Live checks follow the catalogs as they are (`GOANIME_LIVE=1`, never in CI).

## Dependencies

**Toolchain:** Go `1.27.1` → **`1.27.3`**.

**Direct dependencies:**

| Module | From | To |
|---|---|---|
| `charm.land/bubbletea/v2` | `v2.0.9` | `v2.1.0` |
| `github.com/Microsoft/go-winio` | `v0.6.2` | `v0.6.4` |
| `github.com/charmbracelet/x/ansi` | `v0.11.8` | `v0.11.9` |
| `github.com/lrstanley/go-ytdlp` | `v1.5.2` | `v1.5.6` |
| `golang.org/x/net` | `v0.59.0` | `v0.62.0` |
| `golang.org/x/sys` | `v0.48.0` | `v0.49.0` |
| `golang.org/x/term` | `v0.46.0` | `v0.47.0` |
| `github.com/tetratelabs/wazero` | — | `v1.12.0` |
| `github.com/zzl/go-win32api` | — | `v1.2.0` |
| `github.com/mxschmitt/playwright-go` | `v0.6201.1` | removed |

**Notable indirect updates:** `quic-go/quic-go` `v0.62.0` → `v0.64.1`, `klauspost/compress` `v1.20.0` → `v1.20.3`, `andybalholm/brotli` `v1.2.4` → `v1.2.7`, `ProtonMail/go-crypto` `v1.4.1` → `v1.5.2`, `golang.org/x/crypto` `v0.57.0` → `v0.58.0` (now direct, for the manifest signature).

**Watch list:**

- `charmbracelet/ultraviolet` is pinned to a pseudo-version (untagged commit) and needs manual review on each bump.
- The first release built on `ubuntu-24.04` with the signing job: check that the release carries `checksums-sha256.txt.minisig`.
- Windows builds moved to the MSYS2 `UCRT64` toolchain.

---

## Known Limitations

- **The Portuguese dub of Todo Poderoso (2003), and of most Pobreflix and TopCine titles, does not play.** Their only players sit behind a Cloudflare Turnstile that GoAnime does not solve (it ships no browser). GoAnime asks before playing the original audio in its place and names the player that stopped the dub.
- **AnimeFire lists many titles whose CDN has no file**; they are reported as offline.
- **Goyabu** needs a network Cloudflare does not challenge.
- **Windows and macOS binaries are not code-signed.** Verify the download against the minisign-signed checksums; see the README.

## Environment Variables & Flags

New in this release:

| Variable / Flag | Effect |
|---|---|
| `GOANIME_ENABLED_SOURCES` | Turn on opt-in sources (`goyabu`) |
| `GOANIME_DISABLED_SOURCES` | Kill-switch for sources |
| `GOANIME_POBREFLIX_URL` | Repoint the Pobreflix catalog without a release |
| `GOANIME_ANIMEDRIVE_URL` | Point AnimeDrive at a reachable mirror |
| `GOANIME_ANIMESDIGITAL_URL` | Override the AnimesDigital host |
| `GOANIME_TOPCINE_URL`, `GOANIME_STARTFLIX_URL`, `GOANIME_STARTFLIX_PANEL_URL` | Override the TopCine and StartFlix hosts |
| `GOANIME_VIDSRC_URL`, `GOANIME_2EMBED_URL` | Override the vidsrc and 2Embed fallbacks |
| `GOANIME_ANIMEFIRE_API` | Override the AnimeFire API origin |
| `GOANIME_HIANIME_AUDIO` | HiAnime release audio (replaces `GOANIME_ANIDB_LANG`) |
| `GOANIME_TERMINAL=conhost` | Stay in the classic Windows console instead of reopening in Windows Terminal |
| `GOANIME_JAPANESE=1\|0` | Force Japanese glosses on or off |
| `GOANIME_PLAIN=1` | Plain-text TUI (same as `--plain`) |
| `--plain` | Plain-text TUI |
| `--source movietv`, `--source ptbr` | Search every movie/TV source, or every Portuguese source |

Removed: `--sf-window`, `--sf-offscreen`, `GOANIME_SF_HOST`, `GOANIME_SF_OFFSCREEN`, `GOANIME_ANIDB_LANG`.

---

# GoAnime Release Notes - Version 1.8.7

Release date: 2026-09-14

## Highlights

- **SuperFlix survives domain rotations without a new release**: SuperFlix moved its domain five times since 1.8.6 (`.pro` → `.sbs` → `.beer` → `.baby` → `.monster`), and every move used to break playback until a new version shipped. GoAnime now finds the live host on its own, through independent layers that cover each other's failures: a manual pin, the last host that worked (remembered on disk), every alias ever observed (walked concurrently), and — only when all of those fail — a one-line pointer in this repository that maintainers can update to repair installed copies without a release. Fixes #199.
- **SuperFlix plays again, end to end**: the player CDN, signing endpoint, server picker and embed markup all changed. Streams, series, movies and Blogger-hosted titles resolve and play in mpv again.
- **Movies no longer hang before mpv opens**: remote subtitle tracks forced through the HLS demuxer kept mpv stalled for over two minutes. The same tracks are embedded in the stream, so nothing is lost.
- **SuperFlix downloads work again**: current playlist URLs were being sent to the plain MP4 downloader, which saved the playlist text as the episode file.
- **Much faster repeat plays**: replaying an episode now skips the browser entirely. Measured during development: a cached replay went from ~6.8 s to under 200 ms, and a cold resolve from ~19 s to ~8 s.
- **The bypass browser stays out of your way**: it starts minimized and only surfaces when the Cloudflare check actually needs you.
- **New AniDB source**, and **AllAnime has been removed** (see *Breaking Changes*).
- **Metadata survives an AniList outage**: when AniList disables its API, GoAnime says so plainly and falls back to MyAnimeList.

## Breaking Changes

- **AllAnime was removed as a source.** `--source allanime` now fails as an unknown source, and the `--allanime-smart` flag no longer exists. Use `--source anidb`, `animefire`, `goyabu` or `superflix`, or omit `--source` to search all of them.

## Features

### SuperFlix

- **Layered host discovery** resolves the live domain at runtime, in order:
  1. `GOANIME_SF_HOST` — manual pin, no network.
  2. The last host that verified, remembered in the user cache directory.
  3. Every SuperFlix alias ever observed, walked concurrently; the first live one wins, so a dead alias costs its own slot instead of the whole budget.
  4. The repository pointer [`superflix-host.txt`](https://github.com/alvarorichard/GoAnime/blob/main/superflix-host.txt), read only when every alias above has failed — a normal launch never contacts GitHub.
  5. The compiled default, now `superflixapi.monster`.
- **Smart offscreen solver** (on by default): the Cloudflare bypass browser starts minimized and is brought on screen only when the challenge needs a human — when Cloudflare reports a load failure or the check stops clearing — then closes when the solve ends. `--sf-window` restores the always-visible window.
- **Challenge retry**: when the Turnstile widget fails to load ("Não foi possível carregar a verificação"), the solver presses the page's own retry control instead of waiting out its timeout.
- **Browser-free re-signing** through the player's current `/layer/` endpoint, which replaced the retired `getVideo` endpoint. The legacy endpoint remains as a fallback.
- **Signed stream URLs are cached** with the Referer and User-Agent they are bound to, and verified with a single probe before reuse.
- **Blogger-hosted titles** are recognized and handed to the Blogger playback path instead of being treated as a FirePlayer host.

### Sources

- **AniDB source** (`anidb.app`): search, episode listing and stream resolution, included in the daily source-health checks. `GOANIME_ANIDB_LANG` selects subtitled (`jpn`/`sub`, default) or dubbed (`eng`/`dub`) releases.

### Metadata

- **AniList outage handling**: when AniList answers with its "API temporarily disabled" notice, the lookup names the outage instead of reporting a bare `403 Forbidden`, stops re-asking for the rest of the session, and falls back to MyAnimeList (Jikan) for titles, cover art, MAL id, genres and synopsis. Ordinary failures such as rate limits are still treated as transient.
- Jikan requests retry transient failures (5xx, 429) with a backoff above Jikan's published rate limit.
- Season lookups use the same live SuperFlix host as the player, so they follow a domain rotation too.

## Bug Fixes

### SuperFlix playback

- Fix playback breaking on every domain rotation: Go's HTTP client downgraded the player's `POST` requests to `GET` across the redirect, so `/player/bootstrap` returned HTML (#199).
- Fix every stream being rejected with `403` by the player CDN. It now requires the player's `/video/<hash>` page as Referer, the exact User-Agent that obtained the signed URL, the browser's `Accept-Language`, and the `Sec-CH-UA-Mobile`/`Sec-CH-UA-Platform` client hints. The liveness probe was sending incomplete headers and discarding working streams as "dead hosts".
- Fix the automatic server pick never clicking, after the server chooser switched to `.player_select_item` cards.
- Recover the player host and content hash from the captured stream request now that the player no longer calls `getVideo`.
- Fix a spurious "the chosen server failed" warning on healthy servers, caused by the retired `getVideo` endpoint answering `403`.
- Fix Blogger-hosted titles failing with a `404` from a FirePlayer request sent to `blogger.com`. The bogus cache entries this left behind (`host=blogger.com`, `hash=video.g`) are now discarded on read.
- Fix a solve that could hang for minutes: a Playwright protocol round-trip was made on the event dispatch goroutine.
- Remove a fixed 8-second wait for an endpoint that no longer exists, which had been added to every play.
- Fix Cloudflare challenge detection misclassifying `404` responses as challenges.
- Poster images served as direct TMDB URLs are now upgraded to `w500`, like proxied ones.

### Player

- Fix mpv never opening on some SuperFlix movies ("O Fim da Rua"): `--demuxer-lavf-format=hls` applies to every file mpv opens, so each external subtitle failed to open, and SuperFlix passed 27 remote ones. External subtitle files are no longer passed when the HLS format is forced; the same tracks are embedded in the stream and remain selectable.
- Send each CDN header as its own `--http-header-fields-append`, so the comma inside `Accept-Language` is no longer split into malformed fields, and replace mpv's default `libmpv` User-Agent with the one the stream was signed for.

### Downloads

- Fix SuperFlix downloads saving the playlist text as the video. Playlist detection still required a `/cdn/hls/` path segment the player no longer uses; it now keys on a trailing `master.txt`, matching playback. The HLS check is also consistent across all three download paths (addresses #193).
- Fix completed downloads being reported as failed with `read |0: file already closed`: the ffmpeg progress pipe was closed by `Wait` while still being read.
- Fix HTTP/2 fallback issues and improve ffmpeg integration for SuperFlix downloads, including installing a bundled ffmpeg when none is on `PATH`.
- Headers required by the SuperFlix CDN are now passed to ffmpeg and ffprobe as well.

### Other

- Handle Blogger RPC error responses and status codes, so a dead video token fails fast instead of being retried.
- Unit tests no longer make live network calls: SuperFlix host discovery and the AniList wrapper test previously reached real servers and leaked state between tests.

## Improvements

### Security

- Host discovery only follows redirects inside the `superflixapi.*` domain family, and only accepts a host whose page proves it is SuperFlix (its page title, or a genuine Cloudflare challenge). A retired domain re-registered as a parking page cannot be adopted.
- Hosts read from the repository pointer or from the remembered-host file go through the same family check and page verification. The remembered-host file is written with `0600` permissions.

### Diagnostics & Error Handling

- `ErrAniListAPIDisabled` identifies an upstream AniList outage; when the MyAnimeList fallback also fails, the error names both.
- Host-discovery failures report every alias that was tried and why each one failed.

### Testing & CI

- New CI gates: a goroutine leak gate using Go 1.27's `goroutineleak` profile, and a differential fuzz test guarding the JSON decoder migration (`internal/util/jsonx`). The 66.0% coverage gate remains.
- Offline tests drive every host-discovery layer with the real SuperFlix domain names, including dead, parked and hanging aliases.
- Real-browser tests cover the challenge retry button and the minimize/reveal behavior.
- Regression tests pin the CDN header contract, download routing for every observed playlist URL shape, playback and download agreeing on playlist detection, and subtitle handling under a forced HLS demuxer.
- `go-critic` was removed from CI; `golangci-lint` updated to v2.13.1.

### Repo Hygiene

- Add [`superflix-host.txt`](https://github.com/alvarorichard/GoAnime/blob/main/superflix-host.txt), the maintainer-updatable pointer used by host discovery. A test fails if it disagrees with the compiled default.
- Drop stale `go.sum` entries left by earlier dependency bumps.

## Dependencies

**Toolchain:** Go `1.26.5` → **`1.27.1`** (also bumped in the CI, release and source-health workflows).

**Direct dependencies updated:**

| Module | From | To |
|---|---|---|
| `charm.land/bubbles/v2` | `v2.1.1` | `v2.2.1` |
| `charm.land/bubbletea/v2` | `v2.0.8` | `v2.0.9` |
| `charm.land/lipgloss/v2` | `v2.0.5` | `v2.0.6` |
| `charm.land/log/v2` | `v2.0.0` | `v2.0.1` |
| `github.com/PuerkitoBio/goquery` | `v1.12.0` | `v1.13.0` |
| `github.com/enetx/g` | `v1.0.225` | `v1.1.1` |
| `github.com/enetx/surf` | `v1.0.201` | `v1.0.206` |
| `github.com/lrstanley/go-ytdlp` | `v1.3.5` | `v1.5.2` |
| `github.com/mattn/go-sqlite3` | `v1.14.48` | `v1.14.52` |
| `github.com/mxschmitt/playwright-go` | `v0.6100.0` | `v0.6201.1` |
| `github.com/stretchr/testify` | `v1.11.1` | `v1.12.1` |
| `golang.org/x/net` | `v0.57.0` | `v0.59.0` |
| `golang.org/x/sys` | `v0.47.0` | `v0.48.0` |
| `golang.org/x/term` | `v0.45.0` | `v0.46.0` |

**Notable indirect updates:** `quic-go/quic-go` `v0.60.0` → `v0.62.0`, `klauspost/compress` `v1.19.0` → `v1.20.0`, `andybalholm/brotli` `v1.2.2` → `v1.2.4`, `golang.org/x/crypto` `v0.54.0` → `v0.57.0`, `go.mongodb.org/mongo-driver` `v1.17.9` → `v1.17.10`; `gopkg.in/yaml.v3` replaced by `go.yaml.in/yaml/v3`.

**GitHub Actions:** `actions/checkout` v7, `actions/setup-go` v7, `actions/upload-artifact` v7, `actions/download-artifact` v8, `actions/dependency-review-action` v5, `github/codeql-action` v4, `softprops/action-gh-release` v3, `KSXGitHub/github-actions-deploy-aur` v4.2.0.

**Watch list:**

- This is the first release built with the updated `upload-artifact`/`download-artifact` major versions; check that the release job collects every platform binary.
- `mxschmitt/playwright-go` is coupled to a matching browser download at runtime, so it should not be bumped blindly.
- `charmbracelet/ultraviolet` is pinned to a pseudo-version (untagged commit) and needs manual review on each bump.

---

## Environment Variables & Flags

New in this release:

| Variable / Flag | Effect |
|---|---|
| `GOANIME_SF_HOST` | Pin the SuperFlix host (bare host or full origin), skipping discovery |
| `GOANIME_SF_OFFSCREEN` | Bypass browser starts minimized — **on by default**; set `0`, `false`, `no` or `off` to always show it |
| `GOANIME_ANIDB_LANG` | AniDB release language: `jpn`/`sub` (default) or `eng`/`dub` |
| `--sf-window` | Always show the bypass browser window |
| `--sf-offscreen` | Keep the bypass browser minimized (now the default; kept for existing commands) |

Removed: `--allanime-smart`.

---
