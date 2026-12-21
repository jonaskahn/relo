#!/bin/sh
set -u

if [ -x /usr/bin/relo ]; then
	if [ "${1:-remove}" = "purge" ]; then
		/usr/bin/relo uninstall --prepare --wipe || true
	else
		/usr/bin/relo uninstall --prepare || true
	fi
fi

exit 0