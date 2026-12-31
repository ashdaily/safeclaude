#!/usr/bin/env bash
# Prints the Homebrew formula for a release.
# Usage: render.sh VERSION CHECKSUMS_FILE [BASE_URL]
set -euo pipefail

version=$1 checksums=$2
base=${3:-https://github.com/ashdaily/safeclaude/releases/download/v$version}
args=(-e "s|@VERSION@|$version|g" -e "s|@BASE_URL@|$base|g")
for target in darwin_arm64 darwin_amd64 linux_arm64 linux_amd64; do
  sha=$(awk -v f="safeclaude_$target.tar.gz" '$2 == f { print $1 }' "$checksums")
  [ -n "$sha" ] || { echo "no checksum for $target" >&2; exit 1; }
  args+=(-e "s|@SHA_$target@|$sha|g")
done
sed "${args[@]}" "$(dirname "$0")/safeclaude.rb.tmpl"
