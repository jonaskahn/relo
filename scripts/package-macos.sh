#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
version="${VERSION:-0.1.0}"
version="${version#v}"
short="${version%%-*}"
build="${BUILD:-$version}"
[[ "$build" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || {
  echo "the bundle's build version must be three integers (got '$build'); pass BUILD=0.1.<run> for a prerelease" >&2
  exit 1
}
auto_checks=true
[ "$build" != "$version" ] && auto_checks=false
macos_min="${MACOS_MIN_VERSION:-12.0}"

if [ "$#" -gt 0 ]; then
  echo "unknown argument: $1 (signing is automatic; set APPLE_SIGN_IDENTITY to override)" >&2
  exit 2
fi

if [ "$(uname -s)" != "Darwin" ]; then
  echo "building the macOS app requires macOS" >&2
  exit 1
fi

identity="${APPLE_SIGN_IDENTITY:-}"
if [ -z "$identity" ]; then
  count="$(security find-identity -v -p codesigning 2>/dev/null | grep -c "Developer ID Application" || true)"
  if [ "$count" -eq 1 ]; then
    identity="Developer ID Application"
  elif [ "$count" -eq 0 ]; then
    identity="-"
  else
    echo "$count Developer ID identities found; set APPLE_SIGN_IDENTITY to pick one" >&2
    security find-identity -v -p codesigning >&2
    exit 1
  fi
fi

if [ "$identity" != "-" ]; then
  matches="$(security find-identity -v -p codesigning | grep -cF "$identity" || true)"
  if [ "$matches" -ne 1 ]; then
    echo "$matches codesigning identities match \"$identity\"; pass the 40-character hash" >&2
    security find-identity -v -p codesigning >&2
    exit 1
  fi
  echo "signing with \"$identity\""
else
  echo "no Developer ID found; signing ad-hoc"
fi

notarize="0"
apple_id="${APPLE_ID:-}"
apple_team="${APPLE_TEAM_ID:-}"
apple_password="${APPLE_APP_SPECIFIC_PASSWORD:-}"
if [ "$identity" = "-" ]; then
  echo "ad-hoc build; skipping notarization"
elif [ "${NOTARIZE:-1}" = "0" ]; then
  echo "NOTARIZE=0; skipping notarization"
elif [ -n "${NOTARY_KEYCHAIN_PROFILE:-}" ]; then
  notarize="1"
  echo "notarizing with keychain profile \"$NOTARY_KEYCHAIN_PROFILE\""
else
  if [ -z "$apple_team" ]; then
    if [[ "$identity" =~ ^[A-Fa-f0-9]{40}$ ]]; then
      cert_pem="$(security find-certificate -Z "$identity" -p 2>/dev/null || true)"
    else
      cert_pem="$(security find-certificate -c "$identity" -p 2>/dev/null || true)"
    fi
    if [ -n "${cert_pem:-}" ]; then
      apple_team="$(printf '%s' "$cert_pem" | openssl x509 -noout -subject -nameopt multiline 2>/dev/null | awk -F'= ' '/organizationalUnitName/ {print $2; exit}')"
      [ -n "$apple_team" ] && echo "Team ID $apple_team from the signing certificate"
    fi
    unset cert_pem
  fi
  if { [ -z "$apple_id" ] || [ -z "$apple_team" ] || [ -z "$apple_password" ]; } && [ -t 0 ]; then
    if [ -z "$apple_id" ]; then printf 'Apple ID email: '; IFS= read -r apple_id; fi
    if [ -z "$apple_team" ]; then printf 'Apple Team ID: '; IFS= read -r apple_team; fi
    if [ -z "$apple_password" ]; then printf 'app-specific password: '; IFS= read -rs apple_password; printf '\n'; fi
  fi
  if [ -n "$apple_id" ] && [ -n "$apple_team" ] && [ -n "$apple_password" ]; then
    notarize="1"
    echo "notarizing as $apple_id"
  else
    echo "skipping notarization; set APPLE_ID, APPLE_TEAM_ID, and APPLE_APP_SPECIFIC_PASSWORD to enable it" >&2
  fi
fi

app="$root/dist/Relo.app"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$root/dist"

scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
cache="$root/dist/.pkgcache"
mkdir -p "$cache"

macos_ldflag=""
if go tool link -h 2>&1 | grep -q -- "-macos"; then
  macos_ldflag=" -macos=$macos_min"
fi

for arch in arm64 amd64; do
  binary="$cache/relo-darwin-$arch-$version"
  if [ -x "$binary" ]; then
    echo "reusing the $arch binary for $version"
  else
    echo "building the $arch binary"
    (cd "$root/daemon" && GOOS=darwin GOARCH="$arch" CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w$macos_ldflag -X github.com/jonaskahn/relo/internal/cli.version=$version" \
      -o "$binary" ./cmd/relo)
  fi
  slice_minos="$(vtool -show-build "$binary" | awk '$1 == "minos" { print $2 }' | sort -Vu | tail -n 1)"
  if [ "$slice_minos" != "$macos_min" ]; then
    echo "relo-darwin-$arch targets macOS $slice_minos, want $macos_min" >&2
    exit 1
  fi
done
lipo -create -output "$app/Contents/MacOS/Relo" \
  "$cache/relo-darwin-arm64-$version" "$cache/relo-darwin-amd64-$version"
chmod +x "$app/Contents/MacOS/Relo"

# shellcheck source=sparkle-keys.sh
. "$root/scripts/sparkle-keys.sh"
sparkle_root="$(ensure_sparkle)"
mkdir -p "$app/Contents/Frameworks"
rm -rf "$app/Contents/Frameworks/Sparkle.framework"
cp -R "$sparkle_root/Sparkle.framework" "$app/Contents/Frameworks/Sparkle.framework"

for arch in arm64 x86_64; do
  echo "building ReloLauncher $arch"
  swiftc -O -target "${arch}-apple-macos${macos_min}" \
    -F "$app/Contents/Frameworks" \
    -framework Sparkle \
    -Xlinker -rpath -Xlinker @executable_path/../Frameworks \
    -o "$scratch/ReloLauncher-$arch" \
    "$root/packaging/darwin/ReloLauncher.swift"
done
lipo -create -output "$app/Contents/MacOS/ReloLauncher" \
  "$scratch/ReloLauncher-arm64" "$scratch/ReloLauncher-x86_64"
chmod +x "$app/Contents/MacOS/ReloLauncher"

iconset="$(mktemp -d)/Relo.iconset"
mkdir -p "$iconset"
sips -z 16 16 "$root/packaging/darwin/app-icon.png" --out "$iconset/icon_16x16.png" >/dev/null
sips -z 32 32 "$root/packaging/darwin/app-icon.png" --out "$iconset/icon_16x16@2x.png" >/dev/null
sips -z 32 32 "$root/packaging/darwin/app-icon.png" --out "$iconset/icon_32x32.png" >/dev/null
sips -z 64 64 "$root/packaging/darwin/app-icon.png" --out "$iconset/icon_32x32@2x.png" >/dev/null
sips -z 128 128 "$root/packaging/darwin/app-icon.png" --out "$iconset/icon_128x128.png" >/dev/null
sips -z 256 256 "$root/packaging/darwin/app-icon.png" --out "$iconset/icon_128x128@2x.png" >/dev/null
sips -z 256 256 "$root/packaging/darwin/app-icon.png" --out "$iconset/icon_256x256.png" >/dev/null
sips -z 512 512 "$root/packaging/darwin/app-icon.png" --out "$iconset/icon_256x256@2x.png" >/dev/null
sips -z 512 512 "$root/packaging/darwin/app-icon.png" --out "$iconset/icon_512x512.png" >/dev/null
sips -z 1024 1024 "$root/packaging/darwin/app-icon.png" --out "$iconset/icon_512x512@2x.png" >/dev/null
iconutil -c icns "$iconset" -o "$app/Contents/Resources/icon.icns"

public_key="${SPARKLE_PUBLIC_ED_KEY:-}"
if [ -z "$public_key" ]; then
  public_key="$(sparkle_public_key)"
  echo "generated the Sparkle keypair in the login keychain"
fi
sed -e "s/__VERSION__/$short/g" -e "s/__BUILD__/$build/g" \
  -e "s/__SU_AUTO_CHECKS__/$auto_checks/g" \
  -e "s/__SU_PUBLIC_ED_KEY__/$public_key/g" \
  -e "s/__MACOS_MIN_VERSION__/$macos_min/g" \
  "$root/packaging/darwin/Info.plist" > "$app/Contents/Info.plist"

sign() {
  if [ "$identity" = "-" ]; then
    codesign --force --sign "$identity" "$@"
  else
    codesign --force --options runtime --timestamp --sign "$identity" "$@"
  fi
}

sign_outer() {
  sign --identifier com.relo.tray.relo "$1/Contents/MacOS/Relo"
  sign "$1/Contents/MacOS/ReloLauncher"
  sign "$1"
  codesign --verify --deep --strict "$1"
}

sparkle_b="$app/Contents/Frameworks/Sparkle.framework/Versions/B"
sign "$sparkle_b/Autoupdate"
sign "$sparkle_b/Updater.app"
for xpc in "$sparkle_b"/XPCServices/*.xpc; do sign "$xpc"; done
sign "$app/Contents/Frameworks/Sparkle.framework"
sign_outer "$app"

notarize_zip() {
  local zip="$1" app_dir="$2" ticket
  if [ "$notarize" != "1" ]; then
    return 0
  fi
  echo "submitting $zip for notarization"
  if [ -n "${NOTARY_KEYCHAIN_PROFILE:-}" ]; then
    xcrun notarytool submit "$zip" --keychain-profile "$NOTARY_KEYCHAIN_PROFILE" --wait
  else
    xcrun notarytool submit "$zip" --apple-id "$apple_id" --team-id "$apple_team" --password "$apple_password" --wait
  fi
  ticket="$(mktemp -d)/ticketed.app"
  (cd "$app_dir" && ditto -x -k "$zip" "$ticket")
  xcrun stapler staple "$ticket/Relo.app"
  xcrun stapler validate "$ticket/Relo.app"
  (cd "$ticket" && ditto -c -k --keepParent Relo.app "$zip")
  rm -rf "$ticket"
  echo "stapled and re-zipped $zip"
}

(cd "$root/dist" && ditto -c -k --keepParent Relo.app "Relo-$version-universal.zip")
ls -la "$root/dist/Relo-$version-universal.zip"
notarize_zip "$root/dist/Relo-$version-universal.zip" "$root/dist"

mkdir -p "$scratch/arm64"
cp -R "$app" "$scratch/arm64/Relo.app"
  cp "$cache/relo-darwin-arm64-$version" "$scratch/arm64/Relo.app/Contents/MacOS/Relo"
cp "$scratch/ReloLauncher-arm64" "$scratch/arm64/Relo.app/Contents/MacOS/ReloLauncher"
chmod +x "$scratch/arm64/Relo.app/Contents/MacOS/Relo" "$scratch/arm64/Relo.app/Contents/MacOS/ReloLauncher"
sign_outer "$scratch/arm64/Relo.app"
(cd "$root/dist" && ditto -c -k --keepParent "$scratch/arm64/Relo.app" "Relo-$version-arm64.zip")
ls -la "$root/dist/Relo-$version-arm64.zip"
notarize_zip "$root/dist/Relo-$version-arm64.zip" "$scratch/arm64"
