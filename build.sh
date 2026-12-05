#!/usr/bin/env bash
# Builds AdhamGet-Setup.exe and the release zip. Works on Linux or macOS (cross-compiles for Windows).
# Needs: Go 1.21+, zip. go-winres is installed automatically when missing.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")" && pwd)"
VERSION="$(sed -n 's/^const Version = "\(.*\)"/\1/p' "$ROOT/app/main.go")"
OUT="$ROOT/dist/AdhamGet-$VERSION"
WINRES="$(command -v go-winres || true)"
if [ -z "$WINRES" ]; then
  GOBIN="$ROOT/dist/bin" go install github.com/tc-hib/go-winres@latest
  WINRES="$ROOT/dist/bin/go-winres"
fi

echo "== tests"
(cd "$ROOT/app" && go vet ./... && go test -count=1 ./...)

echo "== icons and version info"
(cd "$ROOT/app" && "$WINRES" make --in ../installer/winres-app.json --out rsrc)
(cd "$ROOT/installer" && "$WINRES" make --in winres-setup.json --out rsrc)

echo "== app"
rm -rf "$ROOT/installer/payload" && mkdir -p "$ROOT/installer/payload/extension"
(cd "$ROOT/app" && GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H=windowsgui -s -w" -o ../installer/payload/AdhamGet.exe .)
cp "$ROOT/assets/adhamget.ico" "$ROOT/installer/payload/"
# yt-dlp.exe is bundled so the first video download does not depend on a download. ffmpeg (about 120 MB) is fetched by the app on first use.
YTD="$ROOT/dist/cache/yt-dlp.exe"
if [ ! -s "$YTD" ]; then
  mkdir -p "$ROOT/dist/cache"
  curl -fL --retry 3 -o "$YTD" https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp.exe
fi
[ "${SLIM:-0}" = 1 ] || cp "$YTD" "$ROOT/installer/payload/yt-dlp.exe"  # SLIM=1: leave it out, the app downloads it on first use (zip stays small)
mkdir -p "$ROOT/installer/payload/extension/chromium" "$ROOT/installer/payload/extension/firefox"
EXT="$ROOT/extension"
for f in background.js adrules.js content.js popup.html popup.js icon16.png icon48.png icon128.png; do
  cp "$EXT/$f" "$ROOT/installer/payload/extension/chromium/"; cp "$EXT/$f" "$ROOT/installer/payload/extension/firefox/"
done
cp "$EXT/manifest.json" "$ROOT/installer/payload/extension/chromium/manifest.json"
cp "$EXT/manifest.firefox.json" "$ROOT/installer/payload/extension/firefox/manifest.json"

echo "== installer"
rm -rf "$OUT" && mkdir -p "$OUT/Extension" "$OUT/Source" "$OUT/Portable"
(cd "$ROOT/installer" && GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H=windowsgui -s -w" -o "$OUT/AdhamGet-Setup.exe" .)

echo "== portable (no install: run AdhamGet.exe)"
cp "$ROOT/installer/payload/AdhamGet.exe" "$OUT/Portable/"
[ -f "$ROOT/installer/payload/yt-dlp.exe" ] && cp "$ROOT/installer/payload/yt-dlp.exe" "$OUT/Portable/"

echo "== package"
cp -r "$ROOT/installer/payload/extension/chromium" "$OUT/Extension/Chrome-Edge-Brave"
cp -r "$ROOT/installer/payload/extension/firefox" "$OUT/Extension/Firefox"
cp "$ROOT/installer/README-user.txt" "$OUT/README.txt"; cp "$ROOT/installer/README-user.txt" "$OUT/Extension/README.txt"
git -C "$ROOT" ls-files app installer extension assets docs README.md build.sh | grep -v '^installer/payload' | while read -r f; do
  mkdir -p "$OUT/Source/$(dirname "$f")"; cp "$ROOT/$f" "$OUT/Source/$f"
done
(cd "$ROOT/dist" && rm -f "AdhamGet-$VERSION.zip" && zip -qr "AdhamGet-$VERSION.zip" "AdhamGet-$VERSION")
ls -l "$ROOT/dist/AdhamGet-$VERSION.zip"
