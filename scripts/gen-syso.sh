#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
rsrc_version="v0.10.2"
ico="$root/packaging/windows/icon.ico"
out_dir="${1:-$root/daemon/cmd/relo}"

mkdir -p "$out_dir"
for arch in amd64 arm64; do
  out="$out_dir/relo_windows_$arch.syso"
  echo "generating ${out#"$root"/}"
  go run "github.com/akavel/rsrc@$rsrc_version" \
    -ico "$ico" \
    -arch "$arch" \
    -o "$out"
done
