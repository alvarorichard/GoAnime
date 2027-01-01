# Security Policy

## Supported versions

| Version | Supported |
| --- | --- |
| 2.0.x (latest: 2.0.8) | Yes |
| Earlier versions | No |

Only the latest release receives security fixes. Update with `goanime --update`
or install the latest published release, and verify it as described in the
README.

## Reporting a vulnerability

Please do not open a public issue for a security problem. Report it privately
through GitHub's private vulnerability reporting:

<https://github.com/alvarorichard/GoAnime/security/advisories/new>

(Security tab → **Report a vulnerability**). If that form is unavailable,
contact the maintainer through the repository profile. Reports can be written
in English or Portuguese.

Please include:

- the affected version (`goanime --version`), operating system and architecture,
  and how GoAnime was installed;
- a description of the problem and its impact;
- reproduction steps or a proof of concept;
- relevant logs, with tokens and personal information removed;
- whether you want public credit.

Please do not test against other users' installations or disrupt third-party
sources; keep testing local and non-destructive.

## What to expect

We aim to acknowledge reports within 7 days and coordinate disclosure and a fix
with the reporter. Fixes are published as new immutable releases; there is no
bug bounty program.

## Security model and scope

In scope:

- GoAnime source code and release binaries/installer;
- the updater, its minisign/checksum/probe verification and rollback;
- the release and CI workflows, pinned dependencies and attestations;
- bundled third-party assets (Windows Terminal, GoAnime Glyphs, cfsolve
  profile) and build-time downloads.

The updater verifies the minisign signature of `checksums-sha256.txt` against
the public key embedded in the binary
(`RWSy2CebiZzHgMdnf1JU4Ik3QlgVTQ+gpMKjbdE/dovVSgqaSM1N/5D0`), then the asset's
SHA-256, and probes the downloaded executable with `--version` before replacing
the installed binary. Releases also publish an SPDX SBOM and provenance/SBOM
attestations. Windows binaries are not Authenticode-signed and macOS binaries
are not notarized; verification instructions are in the README and release
notes.

If you believe an update-signing key has been compromised, report it privately
immediately and do not publish details before a replacement release is ready.

Out of scope: vulnerabilities in third-party streaming sites, and in
user-installed mpv, FFmpeg or yt-dlp. Problems in how GoAnime downloads or
executes those components are in scope.
