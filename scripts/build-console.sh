#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root/console"

if [ ! -x node_modules/.bin/vite ]; then
  npm install
fi
npm run prepare
npm run build
