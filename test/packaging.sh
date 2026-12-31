#!/usr/bin/env bash
# Tests install.sh and the apt repository against locally built packages.
# Usage: test/packaging.sh DIST_DIR   (from: goreleaser release --snapshot --clean)
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
DIST=$(cd "$1" && pwd)

# Each image builds a repo with a throwaway key, serves it on localhost,
# installs from it, then upgrades and uninstalls.
# shellcheck disable=SC2016
apt_test='
set -eu
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq && apt-get install -y -qq apt-utils gnupg curl python3 >/dev/null 2>&1
gpg --batch --quiet --passphrase "" --quick-gen-key test@example.com
/src/packaging/apt/build-repo.sh /dist /srv/apt test@example.com
(cd /srv && exec python3 -m http.server 8000 >/dev/null 2>&1) &
sleep 1
export SAFECLAUDE_PAGES_URL=http://127.0.0.1:8000
sh /src/install.sh
safeclaude self version
dpkg-deb -R "$(ls /dist/*_"$(dpkg --print-architecture)".deb)" /new
sed -i "s/^Version: .*/Version: 999.0.0/" /new/DEBIAN/control
mkdir /newdebs && cp /dist/*.deb /newdebs
dpkg-deb -b /new "/newdebs/safeclaude_999.0.0_$(dpkg --print-architecture).deb" >/dev/null
rm -rf /srv/apt && /src/packaging/apt/build-repo.sh /newdebs /srv/apt test@example.com
apt-get update -qq && apt-get upgrade -y -qq >/dev/null 2>&1
dpkg-query -W -f "\${Version}" safeclaude | grep -qx 999.0.0
apt-get remove -y -qq safeclaude >/dev/null 2>&1
test ! -e /usr/bin/safeclaude
'
# shellcheck disable=SC2016
binary_test='
set -eu
apk add -q curl python3
(cd /dist && exec python3 -m http.server 8000 >/dev/null 2>&1) &
sleep 1
export SAFECLAUDE_RELEASES_URL=http://127.0.0.1:8000
sh /src/install.sh
"$HOME/.local/bin/safeclaude" self version
mkdir /bad && cp /dist/*.tar.gz /bad && sed "s/^./x/" /dist/checksums.txt >/bad/checksums.txt
(cd /bad && exec python3 -m http.server 8001 >/dev/null 2>&1) &
sleep 1
rm "$HOME/.local/bin/safeclaude"
! SAFECLAUDE_RELEASES_URL=http://127.0.0.1:8001 sh /src/install.sh
test ! -e "$HOME/.local/bin/safeclaude"
'

logs=$(mktemp -d)
trap 'rm -rf "$logs"' EXIT
start() {
  docker run --rm -v "$ROOT:/src:ro" -v "$DIST:/dist:ro" "$1" sh -c "$2" >"$logs/${1/:/-}" 2>&1 &
}
start debian:stable-slim "$apt_test"; debian=$!
start ubuntu:24.04 "$apt_test"; ubuntu=$!
start alpine:3 "$binary_test"; alpine=$!

status=0
report() {
  if wait "$2"; then echo "ok    $1"; else echo "FAIL  $1"; tail -20 "$logs/${1/:/-}"; status=1; fi
}
report debian:stable-slim "$debian"
report ubuntu:24.04 "$ubuntu"
report alpine:3 "$alpine"
exit $status
