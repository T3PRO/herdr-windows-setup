#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
SRC="$HERE/src"
GO="${GO:-$(command -v go || true)}"
[ -x "$GO" ] || { echo "Go not found. Set GO=/path/to/go/bin/go" >&2; exit 1; }
export GOTOOLCHAIN=local GOFLAGS=-mod=readonly CGO_ENABLED=0 GOOS=windows GOARCH=amd64
OUT="$HERE/dist"
STAGE="$SRC/internal/payload/data"
mkdir -p "$OUT" "$HERE/build"

echo "== test (host)"
( cd "$SRC" && GOOS=linux GOARCH=amd64 "$GO" test ./... )

echo "== tools"
LDFLAGS="-s -w"
( cd "$SRC" && "$GO" build -trimpath -buildvcs=false -ldflags "$LDFLAGS -H=windowsgui" -o "$HERE/build/herdr-launch.exe" ./cmd/herdrwin )
( cd "$SRC" && "$GO" build -trimpath -buildvcs=false -ldflags "$LDFLAGS" -o "$HERE/build/herdr-theme.exe" ./cmd/herdrwin )

echo "== stage payload"
if ! mkdir "$STAGE"; then
  echo "Cannot create the payload staging directory at $STAGE" >&2
  exit 1
fi
trap 'rm -r -- "$STAGE"' EXIT
mkdir "$STAGE"/{herdr,fonts,icons,seed,tools}
cp "$HERE"/payload/herdr/{herdr-windows-x86_64.zip,install.ps1,pinned.json,LICENSE} "$STAGE/herdr/"
cp "$HERE"/payload/fonts/*.ttf "$STAGE/fonts/"
cp "$HERE"/payload/fonts/{manifest.json,FONT-LICENSES.txt,OFL-1.1.txt} "$STAGE/fonts/"
cp "$HERE"/payload/icons/*.ico "$STAGE/icons/"
cp "$HERE"/payload/seed/appearance.json "$HERE"/payload/seed/config.toml "$STAGE/seed/"
cp "$HERE"/build/herdr-launch.exe "$HERE"/build/herdr-theme.exe "$STAGE/tools/"

echo "== setup"
( cd "$SRC" && "$GO" build -trimpath -buildvcs=false -tags setup -ldflags "$LDFLAGS -H=windowsgui" -o "$OUT/HerdrSetup.exe" ./cmd/herdrwin )
( cd "$OUT" && sha256sum HerdrSetup.exe > SHA256SUMS && cat SHA256SUMS && ls -l HerdrSetup.exe )
