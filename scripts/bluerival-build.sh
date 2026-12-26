#!/usr/bin/env bash
# Build the release files of the BlueRival branch into release/: garm and garm-cli for Linux x64, their
# checksums, and the version. The web page must be in webapp/assets already.
#
# The version is the upstream version the branch is based on and our own number: v0.2.2-bluerival.1.
set -euo pipefail
cd "$(dirname "$0")/.."

[ -s webapp/assets/index.html ] || { echo "webapp/assets has no web page" >&2; exit 1; }

base="$(git describe --tags --abbrev=0 --match 'v[0-9]*' --exclude '*-bluerival.*')"
last="$(git tag --list "$base-bluerival.*" | sed 's/.*\.//' | sort -n | tail -1)"
version="$base-bluerival.$(( ${last:-0} + 1 ))"

rm -rf release
mkdir release
for program in garm garm-cli; do
    CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -mod vendor -trimpath \
        -tags osusergo,netgo,sqlite_omit_load_extension \
        -ldflags "-linkmode external -extldflags '-static' -s -w -X github.com/cloudbase/garm/util/appdefaults.Version=$version" \
        -o "release/$program" "./cmd/$program"
    # ldd fails for a static program, which is the wanted result.
    if ldd "release/$program" >/dev/null 2>&1; then echo "$program is not static" >&2; exit 1; fi
    tar -C release --owner=0 --group=0 -czf "release/$program-linux-amd64.tgz" "$program"
done
[ "$(release/garm -version)" = "$version" ] || { echo "garm does not report $version" >&2; exit 1; }
rm release/garm release/garm-cli
echo "$version" > release/VERSION
(cd release && sha256sum ./*.tgz | sed 's# \./# #' > SHA256SUMS)
cat release/VERSION release/SHA256SUMS
