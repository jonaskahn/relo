import { existsSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';

import { quiesce, reloHome } from './daemon.mjs';
import { target } from './platform.mjs';
import { removeDesktopShortcut } from './shortcut.mjs';

const packageRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const binary = resolve(packageRoot, 'bin', target().name);
const home = reloHome();

try {
	removeDesktopShortcut();
	if (existsSync(binary)) {
		spawnSync(binary, ['--home', home, 'uninstall', '--prepare'], { stdio: 'inherit' });
	} else {
		quiesce(home);
	}
} catch (error) {
	console.warn(`relo: could not stop the running daemon; ${error.message}`);
}
