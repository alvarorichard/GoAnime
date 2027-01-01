# cfsolve (Cloudflare gates)

**Off since GoAnime 2.0.7.** Goyabu sits behind a Cloudflare managed challenge,
and Pobreflix's player pages behind a standalone Cloudflare Turnstile. GoAnime
cleared both with [cfsolve](https://github.com/chris124567/cfsolve), a Rust tool
that solves the challenges with no browser. It stopped clearing either gate, and
on 2026-12-22 its author marked it as no longer maintained.

GoAnime no longer bundles, downloads, embeds or searches for the cfsolve
binary:

- Goyabu stays out of the search and the sources screen says it is blocked. On a
  network Cloudflare does not challenge, `GOANIME_ENABLED_SOURCES=goyabu` turns
  it on.
- Pobreflix plays its direct files and falls back to the StartFlix panel.
- Copies left in the config folder, the executable folder or `PATH` are ignored
  and can be deleted. Earlier GoAnime copied one to
  `~/.config/goanime/cfsolve/` on Linux,
  `~/Library/Application Support/goanime/cfsolve/` on macOS,
  `%AppData%\goanime\cfsolve\` on Windows.

## Using your own build

Only `GOANIME_CFSOLVE_BIN` enables cfsolve. It must point at a `challenge`
binary built from the commit in `internal/scraper/cfsolver/cfsolve.lock`,
because cfsolve refuses a browser profile from another commit. GoAnime still
ships that matching profile in `internal/scraper/cfsolver/profile` (MIT
licensed, with its notice) and unpacks it on first use:

    scripts/get-cfsolve.sh --build    # Rust, cmake, libclang

The script builds the locked commit and installs it into the config folder,
then prints the `GOANIME_CFSOLVE_BIN` line to use. With the variable set,
Goyabu joins the search and Pobreflix's gated player is tried. In our last live
tests the solver cleared neither (Pobreflix on 2026-12-16, Goyabu on
2026-12-22); the solver download/embed lookup code was removed in 2.0.8, so
config-folder and `PATH` copies are never picked up automatically.

## Pobreflix's player gate

Pobreflix lists its movies and episodes as player pages on `streambetter.lat`.
Each page renders a Turnstile widget, and the media URL only appears after the
widget is answered:

1. GoAnime fetches `/filme/<tmdb>` (or `/serie/<tmdb>/<season>/<episode>`) and
   reads the widget's sitekey.
2. cfsolve returns a token without loading the page, so the request keeps the
   session that fetched the widget.
3. GoAnime posts the token to `/api/turnstile-verify`, reloads the page with the
   proof in `?tsv=` and the page's own address in `?er=` (without `er` the gate
   is served again), and reads `window.__PLAYER_PARAMS__`.
4. The media proxy is requested with that proof-bearing page as `Referer`; it
   refuses the URL otherwise.

With cfsolve in use, a page that already carries `__PLAYER_PARAMS__` is
played without invoking it, and a title with its own MP4 never needs the player.
Without cfsolve, GoAnime makes no gate requests at all: direct MP4s still play
and the rest takes the previous panel fallback. When every listed player fails,
the player host's page for the TMDB id is tried before that fallback. A catalog
`/api/player?id=<tmdb>` that answers 404 is rebuilt from the TMDB id.
`GOANIME_POBREFLIX_PLAYER_URL` repoints the player host without a release.

## For developers

The solver tests use a fake binary and need nothing installed. The live tests
skip when `GOANIME_CFSOLVE_BIN` is unset:

    go test -tags live -run TestGoyabuThroughCfsolveLive -v ./internal/scraper/providers/goyabu
    go test -tags live -run TestLivePobreflixPlayerThroughCfsolve -v ./internal/scraper/providers/pobreflix

The package keeps only the env-driven discovery, the embedded profile
unpacking and the solver wrapper; the download/embed lookup code is gone. A
replacement implements `netx.ChallengeSolver` (and `netx.TurnstileSolver` for
Pobreflix) and is registered at start-up; Goyabu then returns to the search by
itself.
