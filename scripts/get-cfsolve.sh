#!/usr/bin/env bash
# Builds cfsolve, which GoAnime no longer ships (see docs/CFSOLVE.md), at the
# commit in internal/scraper/cfsolver/cfsolve.lock. The browser profile embedded
# in GoAnime comes from that commit, and cfsolve refuses any other.
#
#   scripts/get-cfsolve.sh --build   needs Rust, cmake and libclang
set -euo pipefail

[ "${1:-}" = "--build" ] || { echo "usage: $0 --build (releases no longer carry cfsolve)" >&2; exit 2; }

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
lock="$root/internal/scraper/cfsolver/cfsolve.lock"
sha="$(sed -n 's/^sha=//p' "$lock" | tr -d '\r')"
repo="$(sed -n 's/^repo=//p' "$lock" | tr -d '\r')"
[ -n "$sha" ] || { echo "no sha in $lock" >&2; exit 1; }

case "$(uname -s)" in
  Darwin) cfg="${HOME}/Library/Application Support" ;;
  *)      cfg="${XDG_CONFIG_HOME:-$HOME/.config}" ;;
esac
dest="$cfg/goanime/cfsolve"

for tool in git cargo cmake; do
  command -v "$tool" >/dev/null || { echo "--build needs $tool" >&2; exit 1; }
done
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
git clone --quiet "$repo" "$work/src"
git -C "$work/src" checkout --quiet "$sha"
(cd "$work/src" && cargo build --release --bin challenge)
mkdir -p "$dest"
install -m 0755 "$work/src/target/release/challenge" "$dest/challenge"
echo "built cfsolve ${sha:0:12} -> $dest/challenge"
echo "to use it: export GOANIME_CFSOLVE_BIN=\"$dest/challenge\""
