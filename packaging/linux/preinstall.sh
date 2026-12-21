#!/bin/sh
set -u

if [ -x /usr/bin/relo ]; then
	/usr/bin/relo daemon stop --force || true
fi
pkill -x relo 2>/dev/null || true
pkill -x relo-desktop 2>/dev/null || true

exit 0