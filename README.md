<p align="center">
  <b>English</b> | <a href="README_pt-br.md">Português</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.png">
    <img src="docs/assets/logo-light.png" alt="GoAnime logo" width="160">
  </picture>
</p>

<h1 align="center">GoAnime</h1>

<p align="center">
  <a href="https://github.com/alvarorichard/GoAnime/actions/workflows/ci.yml"><img src="https://github.com/alvarorichard/GoAnime/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/alvarorichard/GoAnime/releases/latest"><img src="https://img.shields.io/github/v/release/alvarorichard/GoAnime" alt="Latest release"></a>
  <a href="https://pkg.go.dev/github.com/alvarorichard/Goanime/v2/pkg/goanime"><img src="https://pkg.go.dev/badge/github.com/alvarorichard/Goanime/v2/pkg/goanime.svg" alt="Go Reference"></a>
  <a href="https://aur.archlinux.org/packages/goanime"><img src="https://img.shields.io/aur/version/goanime" alt="AUR"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/alvarorichard/GoAnime" alt="License"></a>
</p>

GoAnime is a terminal application for searching, streaming and downloading
anime, movies and TV shows in English and Brazilian Portuguese. It searches
several sources at once, plays the selected episode in
[mpv](https://mpv.io/), and keeps track of where you stopped.

<p align="center">
  <img src="docs/demo/demo.gif" alt="Searching for a title in GoAnime, picking it from the results and streaming it" width="800">
</p>

It is a single binary for Linux, macOS and Windows, and mpv is all it needs to
stream. [FFmpeg](https://ffmpeg.org/) is optional: downloads use it to embed
subtitles, and upscaling a video requires it.

## Contents

- [Features](#features)
- [Installation](#installation)
- [Usage](#usage)
- [Sources](#sources)
- [Configuration](#configuration)
- [Files](#files)
- [Troubleshooting](#troubleshooting)
- [Using GoAnime as a library](#using-goanime-as-a-library)
- [Contributing](#contributing)
- [Community](#community)
- [Acknowledgments](#acknowledgments)
- [Disclaimer](#disclaimer)
- [License](#license)

## Features

- Searches every enabled source in parallel and falls back to another source
  when one fails.
- Subbed and dubbed anime in English and Portuguese, plus Portuguese movies
  and TV shows.
- Streams with quality selection, or downloads a single episode, a range, or
  a whole series.
- Saves downloads with Plex-compatible names (`Anime - S01E01.mp4`).
- Resumes playback and remembers watched episodes.
- Skips the opening from the player menu, using timestamps from AniSkip.
- Discord Rich Presence.
- Anime4K upscaling in real time while you watch, or of video and image files.
- Updates itself with `goanime --update` and can restore the previous binary with `goanime --rollback`.

## Installation

GoAnime uses [mpv](https://mpv.io/) for playback. Install mpv first, unless
you use the Windows installer, which includes it.

Prebuilt binaries for every platform are available on the
[releases page](https://github.com/alvarorichard/GoAnime/releases/latest).

The release binaries have these minimum requirements:

| Platform | Minimum | Architectures |
| -------- | ------- | ------------- |
| Linux    | glibc 2.34 (built on AlmaLinux 9) | x86_64, ARM64 |
| macOS    | 13.0    | Universal: Intel x86_64 + Apple Silicon ARM64 |
| Windows  | 10      | x86_64 |

### Windows

GoAnime ships as a per-user installer and as a portable ZIP. Neither needs
administrator rights.

Download and run `GoAnime-Installer-<version>.exe` from the
[latest release](https://github.com/alvarorichard/GoAnime/releases/latest).
It installs GoAnime and mpv under `%LOCALAPPDATA%\Programs\GoAnime` and adds
that folder and its `bin` subfolder to your **user** `PATH`. It does not ask
for UAC. If an old 1.x all-users installation is found, the installer asks you
to uninstall it first, so two copies do not compete in `PATH`.

If you prefer not to use the installer, download
`goanime-windows-amd64.zip`, extract `goanime-windows-amd64.exe`, rename it to
`goanime.exe` and put it in a folder on your `PATH`. The archive does not
include mpv: [install it](https://mpv.io/installation/) separately. GoAnime
finds `mpv.exe` on your `PATH` or in the same folder as `goanime.exe`.

**Unsigned binaries and SmartScreen.** GoAnime releases are not signed with a
paid Authenticode certificate, so Windows SmartScreen may show "Windows
protected your PC" the first time you run the installer or `goanime.exe`. That
warning is expected for an unsigned project; it does not mean the file is
known to be malicious or safe. Verify the SHA-256 against
`checksums-sha256.txt` (see [Verifying a download](#verifying-a-download)).
Only if it matches, choose **More info** → **Run anyway**. Never disable
SmartScreen globally, and never run a file whose hash you have not checked.

When you launch GoAnime on its own (double-click, Start menu or a desktop
shortcut), it runs in [Windows Terminal](https://aka.ms/terminal) so the
interface gets color, UTF-8 and font fallback. If it started in the classic
console and Windows Terminal is missing, GoAnime tries `winget` once; when
`winget` is unavailable, as in Windows Sandbox, it unpacks the official x64
Windows Terminal build embedded in the executable into
`%LOCALAPPDATA%\GoAnime\WindowsTerminal` and reopens from there. That path
needs neither network nor administrator rights; builds for other
architectures download the official archive instead. Without a usable copy
GoAnime continues in the classic console. Set `GOANIME_TERMINAL=conhost` to
stay in the classic console.

### macOS

```bash
brew install mpv
curl -Lo goanime https://github.com/alvarorichard/GoAnime/releases/latest/download/goanime-darwin-universal
chmod +x goanime
sudo mv goanime /usr/local/bin/
```

The binary is universal and runs on both Apple Silicon and Intel Macs. If you
download it with a browser instead of `curl`, macOS quarantines it and refuses
to run it; clear the flag with
`xattr -d com.apple.quarantine /usr/local/bin/goanime`.

### Arch Linux

GoAnime is available in the [AUR](https://aur.archlinux.org/packages/goanime):

```bash
yay -S goanime
```

### Debian, Ubuntu, Fedora and other distributions

Install mpv with your package manager (`sudo apt install mpv` or
`sudo dnf install mpv`), then:

```bash
curl -LO https://github.com/alvarorichard/GoAnime/releases/latest/download/goanime-linux-amd64.tar.gz
tar -xzf goanime-linux-amd64.tar.gz
sudo install goanime-linux-amd64 /usr/local/bin/goanime
```

For ARM64, replace `amd64` with `arm64`.

### From source

With Go 1.27.5 or later:

```bash
go install github.com/alvarorichard/Goanime/v2/cmd/goanime@latest
```

The v2 module path is `github.com/alvarorichard/Goanime/v2`; library imports
must use that prefix. The previous v1 module remains available at the old path.

Progress tracking is backed by SQLite and requires CGO, so a C compiler must
be available when building. Without one, GoAnime still builds and runs, but
does not track progress. The release binaries are built with SQLite. See
[docs/BUILD_OPTIONS.md](docs/BUILD_OPTIONS.md) for details.

### Verifying a download

Every release includes `checksums-sha256.txt` and its minisign signature
`checksums-sha256.txt.minisig`, an SPDX SBOM (`goanime-<version>.spdx.json`),
and GitHub artifact attestations (SLSA build provenance and an SBOM
attestation). Check what you downloaded:

```bash
sha256sum -c --ignore-missing checksums-sha256.txt   # Linux, after downloading the file and checksums
shasum -a 256 goanime                                 # macOS, the goanime-darwin-universal line
Get-FileHash goanime-windows-amd64.zip                # Windows, in PowerShell
# Verify the checksum manifest itself (minisign):
minisign -V -P 'RWSy2CebiZzHgMdnf1JU4Ik3QlgVTQ+gpMKjbdE/dovVSgqaSM1N/5D0' -m checksums-sha256.txt
```

The same public key is embedded in the updater. `checksums-sha256.txt` is
published in the same release as the binaries, so its SHA-256 alone detects a
corrupted or truncated download, not a compromised release; the minisign
signature and the release attestations cover that:

```bash
gh attestation verify goanime-linux-amd64.tar.gz -R alvarorichard/GoAnime
gh attestation verify goanime-linux-amd64.tar.gz -R alvarorichard/GoAnime --predicate-type https://spdx.dev/Document/v2.3
```

The Windows and macOS binaries are not code-signed; the operating system may
warn on first launch. Published releases are immutable, and
[THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES) lists the licenses of bundled and
external components.

### Updating

| Installed with               | Update with                                                    |
| ---------------------------- | -------------------------------------------------------------- |
| Windows installer (2.0.0+)   | `goanime --update`, or the installer of the new version        |
| Windows installer (1.x)      | The v2.0.0 installer once; after that, `goanime --update`      |
| Windows portable ZIP         | `goanime --update`                                             |
| AUR                          | Your AUR helper, for example `yay -Syu`                        |
| A release binary or archive  | `goanime --update`                                             |
| `go install`                 | The same `go install` command                                  |

`goanime --update` verifies the release's minisign signature over
`checksums-sha256.txt`, checks the asset's SHA-256 digest, and runs the
downloaded binary with `--version` before replacing anything. An exclusive lock
prevents two updates or rollbacks from racing. On Windows it stages the new
executable next to the running one, lets a helper finish the replacement after
GoAnime exits, and keeps the previous binary as `goanime.exe.backup` until the
new version completes a normal session. If the new version does not work,
`goanime --rollback` restores the backup; see
[docs/AUTO_UPDATE.md](docs/AUTO_UPDATE.md) for the full flow.

The per-user Windows installer lives in a folder the user can write to, so
`goanime --update` does not need elevation. On Linux and macOS, if the
executable lives in a folder you cannot write to, such as `/usr/local/bin`,
run `sudo goanime --update`.

## Usage

Run `goanime` without arguments to open search home. Type a name and press
enter, or press `↓` to pick from the lists below: Continue reopens an
episode where you stopped (`enter` resumes, `r` starts over, `e` lists
episodes, `x` removes it), Favorites lists the works you marked with
`ctrl+f` and Recent repeats a past search with its result count. `tab`
switches between ALL, PT-BR, ENGLISH, MOVIES/TV and FAVORITES.
From a result, choose a version with `←` `→` and, for a series, an episode.
Press `F1` for keyboard shortcuts, even while typing a search or filtering a list.
Press `Esc` or `F1` to return to the same field.

You can also pass the name directly:

```bash
goanime "one piece"
```

Use spaces in the name, not hyphens.

### Download library

Press **F4** or **Ctrl+O** from Search or Episodes. The library keeps your
search text and selection intact while you browse.

```bash
goanime --downloads                           # open the library
goanime --list-downloads                      # print dates, sizes and paths
goanime --set-download-dir "$HOME/My Videos"  # save a destination
goanime --reset-download-dir                  # restore the default folders
```

`GOANIME_DOWNLOAD_DIR` sets the default folder for anime, movies and TV instead,
for example `export GOANIME_DOWNLOAD_DIR="$HOME/Videos/GoAnime"`. It must be
under your home folder and is created if missing. It wins over the saved
destination, and `-o` wins over it.

| Key | Action |
| --- | --- |
| ↑ ↓ or j k | Move through the list |
| Enter or → | Open a folder or play a video in mpv |
| ← or Backspace | Go to the parent folder |
| Tab | Switch between all videos and library folders |
| / | Search by title, season or file name |
| o | Sort by date, name or size |
| i / r | Show details / refresh |
| n | Create a default folder or paste a path |
| d | Browse folders and drives to choose a destination |
| 0 | Restore the original folders |
| F1 / Esc | Show shortcuts / go back one step |

#### Choose a folder with the keyboard

1. Press **d** in the library. If the library is empty, **Enter** also opens the picker.
2. Use **↑ ↓** and **Enter** to open a folder. **←** goes up one level.
   Press **Tab** for **Places and drives** to jump to Downloads, your default folder or a drive.
3. Select **Use this folder** or **+ New folder here**. To create a folder,
   type a name such as `Anime` and press **Enter**. You can also create nested
   folders in one step, for example `Anime/Season 1`.
4. Review the path and press **Enter** to save the default. **Esc** goes back
   without saving. GoAnime creates folders only after confirmation and checks
   write access before saving your preference.

Press **/** to search the open folder, **.** to show hidden folders, or **s**
to select a highlighted folder without opening it. **n** starts folder creation
directly. In the library, **n** also accepts a path such as `~/Videos/Anime`.

The destination applies to anime, movies and TV. Command-line paths must be
inside your home directory. To save on another drive, select a folder in the
picker. If the drive is unavailable at startup, GoAnime warns you and uses
the original folders for that run. A one-time `-o` or `--download-dir`
override takes priority.

The library includes videos in the default folders, the saved folder and any
current `-o` folder, including videos you added yourself. Changing destinations
leaves existing files in place. To revisit an earlier folder, run
`goanime --downloads -o ~/OldFolder`. Without an interactive terminal,
`--downloads` prints the list.

### Download from the command line

Anime downloads go to `~/.local/goanime/downloads/anime/` by default.

```bash
goanime -d "one piece" 1                  # episode 1
goanime -d -r "naruto" 1-12               # episodes 1 to 12
goanime -d -a "one piece"                 # every episode
goanime -d --quality 720p "frieren" 1     # a specific quality
goanime -d -o ~/Anime "bleach" 10         # a custom directory
```

Choose a directory inside your home folder without symlinks in the path.

Movies and TV shows use `-dm` and default to `~/.local/goanime/downloads/movies/`:

```bash
goanime -dm "Interstellar"                # a movie
goanime -dm --type tv "Dark" 1 5          # season 1, episode 5
goanime -dm -r "Dark" 1 1-5               # season 1, episodes 1 to 5
goanime -dm -a "Dark"                     # every season
```

Some streams are downloaded with [yt-dlp](https://github.com/yt-dlp/yt-dlp),
which GoAnime fetches on its own the first time it needs it.

Other options:

```bash
goanime --source animefire "jujutsu kaisen"   # search a single source
goanime --upscale --upscale-hq video.mp4      # upscale a file with Anime4K
goanime --update                              # update to the latest release
goanime --rollback                            # restore the binary saved by the last update
goanime --debug "naruto"                      # write a debug log
goanime --clear-history                       # empty CONTINUE and RECENT on the home screen
```

Run `goanime -h` for the full list of options.

### Keys

| Key                   | Action                    |
| --------------------- | ------------------------- |
| `↑` `↓` or `k` `j`    | Move                      |
| Type, or `/`          | Filter the list           |
| `g` `G`               | First or last item        |
| `Enter`               | Select                    |
| `Esc`                 | Go back                   |
| `tab`                 | Switch search scope (search home) |
| `←` `→`               | Choose a version (results) |
| `ctrl+f`              | Add the highlighted work to Favorites, or take it off (results) |
| `r` `e`              | From start, episodes (Continue list) |
| `x`                   | Remove the highlighted row (Continue, Favorites or Recent list) |
| `X`                   | Clear the whole list the row is in, after a `y`/`n` question |
| `d` `D` `A` `m`       | Download one, range, all, options (episodes) |

In a menu that shows a letter beside each option, that letter picks the
option at once; any other key still filters.

The episode list marks the episodes you finished with ✓ and the one you
stopped partway with ◐, and opens where you left off.

### Favorites and your own lists

Press `ctrl+f` on a result to add the work to Favorites, and again to take it
off; a favorite wears a star on its row and in the details. Press `ctrl+l` to
put it in one of your own lists instead (or as well): a screen opens with
"+ Create a new list" on top and every list below it, each with its number of
titles and a mark when the work is already in it. `enter` adds the work to the
highlighted list, or takes it off when it is there, and the screen stays open
so you can choose several lists; `esc` closes it. To make a list, choose
"+ Create a new list" and type a name (up to 40 characters, such as "Weekend
marathon"). The footer and the details always say which key does what.

The FAVORITES tab, beside MOVIES/TV, opens at your lists: "+ Create a new
list" (or press `n`), Favorites (the list `ctrl+f` fills) and the lists you
made, with their number of titles and the day they were created, and on a
wide terminal a panel with the titles inside. `enter` opens a list: its
titles scroll, typing filters them (accents and capitals do not matter),
`enter` on a title searches it, `x` takes it off the list, `X` empties the
list after a `y`/`n` question, and `esc` goes back to your lists. On a list
`x` deletes it after a `y`/`n` question (its titles are not deleted from
anywhere, only the list goes) and `r` renames it. Favorites itself cannot be
renamed or deleted. The home screen also shows the first eight Favorites
between CONTINUE and RECENT, with a "+N more" line; coming back from a search
reopens the tab and row you left. Everything is one small file,
`favorites.json`, next to the watch history (`~/.local/goanime/tracking/` on
Linux and macOS, `%LOCALAPPDATA%\GoAnime\tracking\` on Windows), so it works
on every platform and without SQLite.

### Forgetting your history

The search home screen keeps two lists: CONTINUE, the shows you have watched,
and RECENT, your latest searches. Remove a row with `x`, or empty a whole list
with `X`. Removing a show from CONTINUE removes every episode of it you have
watched, so it does not come back with an older one.

From the command line:

```bash
goanime --clear-continue    # empty CONTINUE (the watch history)
goanime --clear-recent      # empty RECENT
goanime --clear-history     # both
goanime --clear-history --yes    # without asking (also needed in a script)
```

Each one asks first. Without a terminal to ask on, and without `--yes`, nothing
is cleared.

### While watching

While mpv plays, the terminal shows the player menu, with how far the episode
has played:

| Key   | Option                           | What it does                                           |
| ----- | -------------------------------- | ------------------------------------------------------ |
| `n`   | Next episode                     | Play the next episode                                  |
| `p`   | Previous episode                 | Play the previous episode                              |
| `e`   | Select episode                   | Pick another episode from the list                     |
| `c`   | Change anime                     | Search for another title                               |
| `s`   | Skip intro                       | Jump past the opening, when AniSkip has its timestamps |
| `a`   | Audio track                      | Switch the audio track, when there is more than one    |
| `t`   | Subtitles                        | Switch or turn off subtitles, when there are any       |
| `Esc` | ← Back                           | Return to the download and playback menu               |
| `q`   | Exit                             | Close mpv and quit                                     |

For a movie, the menu offers Replay movie (`r`), Change movie (`c`), the track
options, ← Back and Exit. When an episode or movie has saved progress, GoAnime
asks whether to resume from where you stopped.

### Real-time upscaling

Real-time Upscale, in the menu before playback, applies
[Anime4K](https://github.com/bloc97/Anime4K) shaders in mpv. The first time,
choose Setup shaders to download them, then pick a mode. Each mode's label
says what it is for, from Performance for a weak GPU to Ultra for SD sources.

### Your mpv configuration

When GoAnime finds a configuration of yours, it starts mpv with it, so
`mpv.conf`, `input.conf`, scripts (uosc, thumbfast), script-opts and shaders in
`~/.config/mpv/` (`%APPDATA%\mpv` on Windows) apply as they do when you run mpv
yourself. GoAnime looks in `$MPV_HOME`, `$XDG_CONFIG_HOME/mpv`,
`~/.config/mpv` and the legacy `~/.mpv`, and counts a folder only if it holds an
`mpv.conf`, `input.conf`, `scripts`, `script-opts`, `script-modules`,
`shaders`, `fonts` or `lua-settings`. With no such config, GoAnime keeps its
own tuned start (`--no-config`, `--profile=fast`), which is lighter on weak
machines.

Command-line options win over `mpv.conf`, so a few settings that GoAnime
depends on are fixed for its playback: `keep-open`, `idle`, `loop-file` and
`loop-playlist` are off so mpv exits when the episode ends, and
`resume-playback` is off because GoAnime resumes from its own saved position.
GoAnime also sets `hwdec=auto-safe` and the `vo` fallback chain, so it can
start on machines where mpv's default output fails; a `vo` or `hwdec`
in your `mpv.conf` is overridden, so to use your own, play the file in mpv
directly. It
does not force `profile=fast` when your config is loaded.

To start mpv with `--no-config`, as earlier versions did, set
`GOANIME_MPV_CONFIG=off` (also `0`, `false`, `no` or `none`). Do this first
when playback fails and your config is the suspect.

## Sources

GoAnime searches several anime and movie/TV sites at once, in English and
Portuguese. They are third-party websites and change without notice, so one
can stop working until it is updated. The list of sources, how to pick one
with `--source` and per-source notes are in [docs/SOURCES.md](docs/SOURCES.md).

In the live check on 2027-01-01, 11 sources answered and played; Goyabu and
Pomfy were blocked by an HTTP 403/challenge. Pomfy's text search uses TMDB,
trying `TMDB_API_KEY` first and falling back to a public key pool, and
`GOANIME_POMFY_URL` can point it at a mirror. On networks Cloudflare does not
challenge, `GOANIME_ENABLED_SOURCES=goyabu` enables Goyabu; `GOANIME_CFSOLVE_BIN`
is the only way to opt into cfsolve with your own build.

## Configuration

GoAnime needs no configuration file. A few environment variables cover less
common needs:

| Variable                      | Description                                                              |
| ----------------------------- | ------------------------------------------------------------------------ |
| `GOANIME_ENABLED_SOURCES`     | Comma-separated sources to enable, such as `goyabu`                      |
| `GOANIME_DISABLED_SOURCES`    | Comma-separated sources to skip                                          |
| `GOANIME_THEME`               | `dark`, `light` or `auto` (default): `auto` asks the terminal once for its background. Any other value is the name of a [color theme](#themes) |
| `GOANIME_LANG`                | `pt-BR` enables Portuguese throughout the interactive interface, from search and episode selection to playback and downloads. The default is English. |
| `GOANIME_TERMINAL`            | `conhost` keeps Windows GoAnime in the classic console instead of reopening it in Windows Terminal |
| `GOANIME_NO_ANIMATION`        | Set to `1` to stop the motion and transitions of every theme |
| `GOANIME_PLAIN`               | Set to `1` for the plain interface: no colors, no Japanese glosses, ASCII only (same as `--plain`, `NO_COLOR` or `TERM=dumb`) |
| `GOANIME_SKIP_INTRO`          | Set to `1` to open search immediately and skip the first-launch dragon animation. |
| `GOANIME_JAPANESE`            | `1` always shows the Japanese glosses, `0` always hides them; unset, GoAnime shows them where the terminal has a font for them |
| `GOANIME_HIANIME_AUDIO`       | HiAnime audio: `sub` (default) or `dub`. `--audio` wins over it          |
| `GOANIME_MIRURO_AUDIO`        | Miruro audio: `sub` (default) or `dub`. `--audio` wins over it           |
| `GOANIME_CFSOLVE_BIN`         | Path to your own cfsolve `challenge` binary; cfsolve is off unless set, and leftover copies in the config folder or `PATH` are ignored |
| `GOANIME_STRICT_SOURCE`       | Set to `1` to report an error instead of guessing an unknown source      |
| `GOANIME_ANIMEFIRE_API`       | Address of the AnimeFire API                                             |
| `GOANIME_ANIMEDRIVE_URL`      | Address of AnimeDrive                                                    |
| `GOANIME_POBREFLIX_URL`       | Address of Pobreflix                                                     |
| `GOANIME_POBREFLIX_PLAYER_URL`| Address of its Turnstile-gated player (`https://streambetter.lat`)       |
| `GOANIME_STARTFLIX_URL`       | Address of StartFlix                                                     |
| `GOANIME_STARTFLIX_PANEL_URL` | Address of the StartFlix video panel                                     |
| `GOANIME_TOPCINE_URL`         | Address of TopCine                                                       |
| `GOANIME_POMFY_URL`           | Address of Pomfy (`https://pomfy.my`)                                    |
| `TMDB_API_KEY`                | A [TMDB](https://www.themoviedb.org/settings/api) key for movie, TV and season details; Pomfy tries it first, then falls back to a public key pool |
| `OMDB_API_KEY`                | An [OMDb](https://www.omdbapi.com/apikey.aspx) key to use instead of the shared demo key |

Press `F2` on the search home screen to choose the interface language. Use the arrow keys and press `Enter` to apply and save your choice. A supported `GOANIME_LANG` value takes priority when GoAnime starts.

The address variables point a source at a new domain when its site moves,
without waiting for a new release.

### Themes

GoAnime draws every screen from one color theme. The default, `goanime`, uses
the palette of goanime.online and follows a dark or light terminal. Fourteen more
ship with it: `high-contrast`, `dracula`, `nord`, `gruvbox`, `catppuccin`,
`tokyo-night`, `solarized-dark`, `solarized-light`, `evangelion`,
`evangelion-unit01`, `evangelion-unit02`, `evangelion-classic`,
`evangelion-01-classic` and `evangelion-02-classic`. The three Evangelion themes (orange
on black, violet and green, red and yellow) also change the layout into a
quiet control room: thin rules, a framed search, the time left of an episode as a
battery countdown with its synchro ratio, and the three MAGI voting while the
sources answer. Nothing on screen is there only to decorate. Red and warning
stripes appear only when something failed, and the countdown turns red in the
last tenth of an episode. A theme of yours with one of them as `base` keeps the
layout.

The three `-classic` themes are the same units in the original layout, for
those who prefer it: warning stripes on the rules, the monitor frame around
every screen, the PATTERN BLUE plate, SEELE's monoliths, the MAGI panel and the
synchro graphs, the launch sequence on the loading screen, and the Japanese
captions where the font draws them. They share the palette of the quiet theme
of the same unit, with its second accent color back.

Every colored theme opens its screens from the middle outward, and shows a
loading screen while something is fetched: the name of what loads and a
hairline that a bright stretch sweeps along, in the theme's own colors. It
claims no progress it does not know. The Evangelion themes also move a little
more: the countdown colon blinks, a glint runs along the synchro bar, and a
short boot sequence plays when GoAnime opens (typing or any other key skips
it). The motion uses only colors and text, so it works in any terminal and over
SSH. Set `GOANIME_NO_ANIMATION=1` to keep everything still; plain mode is
always still.

One accent color carries the identity; structure is grey and red is only for
failure. Japanese appears only where it means something: the opening, a
finished or failed download, and an episode's title card (`第十九話`). Every
screen has its own plain title on the header rule, downloads show the
percentage in the countdown's figures with the real speed and time left, and
confirmations are console windows.

The series briefing stays in the terminal between screens. It shows the series
title, episode count, source and audio when available. On a wide screen, the
episode picker shows the highlighted episode, numbered as the series writes its
episodes, and your watch progress for the whole series, even when you filter the
list. The watched count comes from your local history.

The home screen is quiet: the console on the left (search, an emblem of the
A.T. Field rings under it, continue watching, favorites and recent searches) and, on a wide terminal, one
instrument on the right: the battery countdown of the highlighted episode, or
the local time when there is none. Smaller terminals get the console
alone, and very small ones the usual home screen.

A theme with one palette
keeps it on a dark or a light terminal; `goanime` and `high-contrast` have both
and follow the terminal.

Press `F3` (or `Ctrl+T`) on the search home screen to open the themes screen.
Moving the highlight applies that theme to the whole screen at once, with no
restart. `Enter` keeps the highlighted theme and saves it for the next launch,
and `Esc` puts the previous theme back. `n` writes a copy of the highlighted
theme for you to edit, and `r` reads your theme files again. The screens opened
afterwards use the same theme. With `--plain`, `NO_COLOR` or `TERM=dumb` there
are no colors to change, so themes have no effect.

From the command line:

```bash
goanime --list-themes                          # every theme, and the folder for your own
goanime --theme nord                           # use a theme for this run
goanime --set-theme dracula                    # save a theme as the default
goanime --new-theme mine --theme-base nord     # create a theme file to edit
```

The theme comes from `--theme`, then `GOANIME_THEME` with a theme name, then the
saved choice, then `goanime`. A name that does not exist is an error for
`--theme` and `--set-theme`, and is skipped with a warning for the other two.

Your own themes are JSON files in the `themes` folder (see [Files](#files)).
`--new-theme` writes one with every color filled in. A file can also start from
a built-in theme with `base` and set only the colors it changes:

```json
{
  "version": 1,
  "name": "midnight",
  "description": "Nord with a pink accent",
  "base": "nord",
  "colors": {
    "accent": "#D6336C",
    "primary": "#F783AC",
    "on_accent": "#FFFFFF"
  }
}
```

| Field         | Meaning                                                                                      |
| ------------- | -------------------------------------------------------------------------------------------- |
| `name`        | Lower-case letters, digits, `-` and `_`, up to 32 characters. Defaults to the file name. A built-in name, `dark`, `light`, `auto`, `default` and `none` are taken. |
| `description` | Shown beside the name on the themes screen and in `--list-themes`.                           |
| `base`        | A built-in theme to take the colors from.                                                    |
| `variant`     | `dark` (default) or `light`: the palette to take from `base`, and whether the theme is drawn as a dark or a light terminal. |
| `colors`      | Colors as `#RGB` or `#RRGGBB`. Without `base`, the fourteen required ones must all be set.   |

The required colors are `background`, `text`, `soft`, `muted`, `faint`,
`border`, `raised`, `primary`, `accent`, `on_accent`, `panel`, `panel_text`,
`panel_muted` and `panel_label`. The optional ones, `selected_muted`,
`selected_faint`, `panel_tone`, `panel_track`, `panel_code`,
`panel_code_text` and `alert` (the countdown of the Evangelion layout), are worked out from the others when left out. `accent` fills
the header and the highlighted row, with `on_accent` for the text on it, and
`panel` is the fill of the details panel.

A file that is not valid JSON, has an unknown or unreadable color, or has a bad
name is skipped; GoAnime says which at startup and `--list-themes` lists it. A
theme whose colors are hard to read (below 4.5:1 for text, soft text, panel text
and the text on the accent, or 3:1 for muted text and the accents) still loads, and is marked `low contrast` on the themes screen and
in `--list-themes`.

## Files

| What            | Linux                                   | macOS                                                     | Windows                                       |
| --------------- | --------------------------------------- | --------------------------------------------------------- | --------------------------------------------- |
| Watch history   | `~/.local/goanime/tracking/progress.db` | `~/.local/goanime/tracking/progress.db`                   | `%LOCALAPPDATA%\GoAnime\tracking\progress.db` |
| Downloads       | `~/.local/goanime/downloads/`           | `~/.local/goanime/downloads/`                             | `%USERPROFILE%\.local\goanime\downloads\`     |
| Debug logs      | `~/.local/share/goanime/logs/`          | `~/Library/Logs/GoAnime/`                                 | `%LOCALAPPDATA%\GoAnime\logs\`                 |
| Anime4K shaders | `~/.config/goanime/anime4k-shaders/`    | `~/Library/Application Support/goanime/anime4k-shaders/`  | `%APPDATA%\goanime\anime4k-shaders\`           |
| Chosen theme    | `~/.config/goanime/theme.json`          | `~/Library/Application Support/goanime/theme.json`        | `%APPDATA%\goanime\theme.json`                |
| Your themes     | `~/.config/goanime/themes/`             | `~/Library/Application Support/goanime/themes/`           | `%APPDATA%\goanime\themes\`                   |
| yt-dlp          | `~/.cache/go-ytdlp/`                    | `~/Library/Caches/go-ytdlp/`                              | `%LOCALAPPDATA%\go-ytdlp\`                      |
| Japanese font   | `~/.local/share/fonts/goanime/`         | —                                                         | —                                             |

On Linux, the shader, theme and yt-dlp folders follow `XDG_CONFIG_HOME` and
`XDG_CACHE_HOME` when they are set, and the font folder follows
`XDG_DATA_HOME`. Deleting the watch history file resets
all progress. To uninstall GoAnime, remove the executable (or, with the
Windows installer, uninstall it from Settings) and delete the folders above
that you no longer need.

## Troubleshooting

### AnimeDrive search times out

AnimeDrive can take longer to answer when the site is busy. Its search uses
the full source deadline, without restarting a request at the shorter HTTP
client timeout. The host is also intermittently unreachable from some
networks. If it still times out, point `GOANIME_ANIMEDRIVE_URL` at a reachable
mirror, try again later, or use `--source` to search another source. Include a
debug log when reporting the problem.

### Reporting a problem

Open a
[bug report](https://github.com/alvarorichard/GoAnime/issues/new?template=bug_report.yml)
and attach a debug log to it:

1. Run the same command again with `--debug` added, for example
   `goanime --debug "naruto"`, and repeat what you did until the problem
   happens.
2. When it starts, GoAnime prints the path of the log file. Each run writes a
   new file named `goanime_<date>_<time>.log` in this folder:

   | System  | Folder                         |
   | ------- | ------------------------------ |
   | Windows | `%LOCALAPPDATA%\GoAnime\logs`  |
   | macOS   | `~/Library/Logs/GoAnime`       |
   | Linux   | `~/.local/share/goanime/logs`  |

3. Attach the newest file to the issue, together with the command you ran.
   The log already starts with your operating system, terminal, the versions
   of mpv, yt-dlp and ffmpeg, which sources are on, and how each provider
   answered. Passwords, tokens, one-time tickets and your home folder are
   removed before anything is written, so it is safe to attach as it is.

If GoAnime crashes, it saves a `crash_<date>_<time>_<id>.log` in the same
folder without needing `--debug`, and prints its path. Attach that file.
[What is collected, and what never is](docs/DIAGNOSTICS.md).

The log lists the titles you searched and paths on your computer, which can
include your user name. Read it before attaching if that matters to you.

### mpv is not found

Make sure `mpv --version` works in the same terminal you run GoAnime from.
On Windows, open a new terminal after installing so the updated `PATH` is
picked up.

### Japanese characters show as boxes

The Japanese beside each heading (ゴーアニメ, 探索) is drawn with the
terminal's fonts. When none of them has Japanese, GoAnime hides it instead
of showing boxes:

- **Linux**: GoAnime installs GoAnime Glyphs, an 11 KB font with just those
  characters, in `~/.local/share/fonts/goanime/`. Close and reopen the
  terminal to see them. A full Japanese font works too, such as
  `noto-fonts-cjk` on Arch Linux, `fonts-noto-cjk` on Debian and Ubuntu or
  `google-noto-sans-cjk-fonts` on Fedora.
- **Windows**: GoAnime opens itself in Windows Terminal, which has font
  fallback. `GOANIME_TERMINAL=conhost` keeps the classic console, where the
  Japanese stays hidden.
- **Linux virtual console** (`TERM=linux`): its font has no Japanese, so it
  stays hidden.

`GOANIME_JAPANESE=1` shows it anyway, `GOANIME_JAPANESE=0` hides it
everywhere. The font is never installed with `GOANIME_JAPANESE=0` or in the
plain interface.

## Using GoAnime as a library

The search and scraping code is exposed as a public Go package:

```go
client := goanime.NewClient()
results, err := client.SearchAnime("One Piece", nil)
```

Search covers every source. Episode lists and stream URLs are available for
AnimeFire results only for now. [docs/LIBRARY_USAGE.md](docs/LIBRARY_USAGE.md)
walks through the API, and [pkg/goanime/examples](pkg/goanime/examples) has
complete programs.

## Contributing

Bug reports, fixes and new sources are welcome.

Most of the maintenance work in GoAnime is keeping sources working as the
sites behind them change, and that is also the easiest way to start
contributing: the [source health workflow](https://github.com/alvarorichard/GoAnime/actions/workflows/source-health.yml)
shows which sources are failing, and each source is a self-contained package
under `internal/scraper/providers`. To add a new one, follow
[docs/ADDING_A_SOURCE.md](docs/ADDING_A_SOURCE.md), which uses Goyabu as the
reference implementation.

To build and test:

```bash
git clone https://github.com/alvarorichard/GoAnime.git
cd GoAnime
git checkout dev
go build ./cmd/goanime
go test -short ./...
```

Development happens on the `dev` branch. Create your branch from `dev` and
open pull requests against `dev`; `main` only receives releases.
[CONTRIBUTING.md](CONTRIBUTING.md) lists the checks to run before opening a
pull request, and [docs/Development.md](docs/Development.md) covers code style
and the rest of the workflow.

## Community

<p align="center">
  <a href="https://matrix.to/#/#goanime:matrix.org"><img src="https://img.shields.io/badge/Join_us_on-Matrix-000000?style=for-the-badge&logo=matrix&logoColor=white" alt="Join the GoAnime community on Matrix"></a>
</p>

- [Matrix](https://matrix.to/#/#goanime:matrix.org) (`#goanime:matrix.org`), the recommended place for
  questions, feedback and release announcements.
- [GoAnime Mobile](https://github.com/alvarorichard/goanime-mobile), the
  Android version.
- [goanime.online](https://goanime.online/), the project website, with an
  overview of GoAnime and installation instructions.

## Acknowledgments

GoAnime is built on the work of these projects:

- [mpv](https://mpv.io/) plays every stream.
- [AniSkip](https://github.com/aniskip) provides the opening timestamps.
- [AniList](https://anilist.co/) and [Jikan](https://jikan.moe/), an
  unofficial MyAnimeList API, provide anime metadata.
- [TMDB](https://www.themoviedb.org/) and [OMDb](https://www.omdbapi.com/)
  provide movie and TV metadata.
- [Anime4K](https://github.com/bloc97/Anime4K) provides the upscaling
  algorithm and shaders.
- [yt-dlp](https://github.com/yt-dlp/yt-dlp) handles some downloads.
- [Bubble Tea](https://github.com/charmbracelet/bubbletea),
  [Huh](https://github.com/charmbracelet/huh) and
  [Lip Gloss](https://github.com/charmbracelet/lipgloss) build the terminal
  interface.
- [Noto Sans CJK](https://github.com/notofonts/noto-cjk) is the source of
  GoAnime Glyphs, the Japanese font GoAnime installs on Linux (SIL Open Font
  License).
- [Windows Terminal](https://github.com/microsoft/terminal) is bundled for
  standalone Windows launches (MIT; its `NOTICE.html` is included).
- [cfsolve](https://github.com/chris124567/cfsolve) is the source of the
  MIT-licensed browser profile used with `GOANIME_CFSOLVE_BIN`.
- [ani-cli](https://github.com/pystardust/ani-cli) inspired the project.

## Disclaimer

GoAnime does not host, upload or distribute any media. It retrieves content
that third-party websites make publicly available and is not affiliated with
any of them. Users are responsible for complying with the laws of their
country.

## License

GoAnime is released under the [MIT License](LICENSE). Third-party components,
license texts and source offers (including mpv, Windows Terminal, Noto Sans
CJK and cfsolve) are listed in
[THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES). Security reports: see
[SECURITY.md](SECURITY.md).
