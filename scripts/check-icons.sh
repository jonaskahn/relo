#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
staging="$(mktemp -d)"
trap 'rm -rf "$staging"' EXIT

echo "=== Relo asset drift check ==="
host="$(cd "$root/daemon" && go env GOHOSTOS)/$(cd "$root/daemon" && go env GOHOSTARCH)"
if [ "$host" = "linux/amd64" ]; then
  (cd "$root/daemon" && go run ./tools/genicons -root "$root" -check)
else
  echo "host is $host, not linux/amd64: proving the generator runs and every derived file exists"
  mkdir -p "$staging/assets"
  cp "$root/assets/logo.svg" "$staging/assets/"
  cp "$root/assets/logo-mark.svg" "$staging/assets/"
  (cd "$root/daemon" && go run ./tools/genicons -root "$staging" >/dev/null)
  for derived in \
    assets/logo.png \
    packaging/darwin/app-icon.png \
    daemon/internal/desktop/assets/app-icon.png \
    daemon/internal/desktop/assets/icon.png \
    daemon/internal/desktop/assets/icon-template.png \
    packaging/windows/icon.ico \
    daemon/internal/server/assets/favicon.ico \
    console/static/favicon.ico \
    packaging/linux/icons/16x16/apps/relo.png \
    packaging/linux/icons/1024x1024/apps/relo.png; do
    if [ -f "$staging/$derived" ] && [ -f "$root/$derived" ]; then
      continue
    fi
    echo "FAIL: $root/$derived is missing (run make icons)"
    exit 1
  done
fi

"$root/scripts/gen-syso.sh" "$staging/daemon/cmd/relo" >/dev/null
drift=0
for arch in amd64 arm64; do
  syso="daemon/cmd/relo/relo_windows_$arch.syso"
  if ! cmp -s "$staging/$syso" "$root/$syso"; then
    echo "FAIL: $root/$syso differs from the generated file (run make icons)"
    drift=1
  fi
done
if ! cmp -s "$root/assets/logo.svg" "$root/console/static/logo.svg"; then
  echo "FAIL: $root/console/static/logo.svg differs from assets/logo.svg (run make icons)"
  drift=1
fi

if [ "$drift" -eq 0 ]; then
  echo "OK: every committed asset matches its source"
fi
exit "$drift"
