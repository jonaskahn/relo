#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
arches="${ARCH:-amd64 arm64}"
version="${VERSION:-0.1.0}"
version="${version#v}"
case "$version" in
  [0-9]*) ;;
  *) version="0.0.0-$version" ;;
esac

if ! command -v nfpm >/dev/null 2>&1; then
  gopath_bin="$(go env GOPATH)/bin"
  if [ -x "$gopath_bin/nfpm" ]; then
    PATH="$gopath_bin:$PATH"
    export PATH
  else
    echo "nfpm is not installed: go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.46.0" >&2
    exit 1
  fi
fi

mkdir -p "$root/dist"

cache="$root/dist/.pkgcache"
mkdir -p "$cache"

cd "$root"

for arch in $arches; do
  binary="$cache/relo-linux-$arch-$version"
  if [ -x "$binary" ]; then
    echo "reusing the $arch binary for $version"
  else
    echo "building the $arch binary"
    (cd "$root/daemon" && GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X github.com/jonaskahn/relo/internal/cli.version=$version" \
      -o "$binary" ./cmd/relo)
  fi

  for format in deb rpm; do
    ARCH="$arch" VERSION="$version" BINARY="$binary" \
      nfpm package --config packaging/linux/nfpm.yaml --packager "$format" \
      --target "dist/Relo-Setup-$version-$arch.$format"
  done
done
ls -la "$root/dist/Relo-Setup-"*.{deb,rpm}
