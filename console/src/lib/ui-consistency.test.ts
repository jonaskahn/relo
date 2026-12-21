import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

function files(dir: string): string[] {
	const out: string[] = [];
	for (const name of readdirSync(dir)) {
		const path = join(dir, name);
		if (statSync(path).isDirectory()) {
			out.push(...files(path));
			continue;
		}
		if (name.endsWith('.svelte')) out.push(path);
	}
	return out;
}

const SRC = 'src';
const SVELTE_FILES = files(SRC);

const ELEMENT_CLASS = /<(button|a|input|select|textarea)[^>]*?class="([^"]*)"/g;
const TRIGGER_CLASS = /<(Popover|DropdownMenu|Tooltip|Dialog)[.]Trigger[^>]*?class="([^"]*)"/g;
const BUTTON_CLASS = /<Button[^>]*?class="([^"]*)"/g;

const FORBIDDEN_TOKENS = [
	'h-7',
	'h-8',
	'h-10',
	'h-11',
	'size-7',
	'size-8',
	'size-10',
	'rounded-full'
];

const BARE_ELSE = /^\s*:else\b/m;

function forbiddenToken(classes: string): string {
	const tokens = classes.split(/\s+/);
	return FORBIDDEN_TOKENS.find((token) => tokens.includes(token)) ?? '';
}

const RAW_BUTTON = /<button([^>]*)>/g;
const PATTERN_ATTR = /data-plain|role=|aria-current=|aria-checked=|aria-expanded=|aria-pressed=/;

describe('control consistency', () => {
	it('scans the component tree', () => {
		expect(SVELTE_FILES.length).toBeGreaterThan(50);
	});

	it('keeps ad-hoc heights and pill corners off every control', () => {
		for (const path of SVELTE_FILES) {
			const inUi = path.includes(join(SRC, 'lib', 'components', 'ui'));
			if (inUi) continue;
			const text = readFileSync(path, 'utf8');
			for (const regex of [ELEMENT_CLASS, TRIGGER_CLASS, BUTTON_CLASS]) {
				regex.lastIndex = 0;
				for (const match of text.matchAll(regex)) {
					const classes = match[1] ?? match[2];
					const found = forbiddenToken(classes);
					expect(found === '', path + ' uses ' + found + ' on: ' + classes).toBe(true);
				}
			}
		}
	});

	it('keeps raw buttons to list-pattern controls or full-row targets', () => {
		let seen = 0;
		for (const path of SVELTE_FILES) {
			const inUi = path.includes(join(SRC, 'lib', 'components', 'ui'));
			if (inUi) continue;
			const text = readFileSync(path, 'utf8');
			for (const match of text.matchAll(RAW_BUTTON)) {
				seen += 1;
				const attrs = match[1];
				expect(
					PATTERN_ATTR.test(attrs),
					path + ' has a bare <button' + attrs.slice(0, 60) + '>'
				).toBe(true);
			}
		}
		expect(seen).toBeGreaterThan(10);
	});

	it('leaves the menu item highlight to the one app.css rule', () => {
		for (const path of SVELTE_FILES) {
			const text = readFileSync(path, 'utf8');
			expect(
				!text.includes('data-highlighted:bg-hover'),
				path + ' styles its own menu item highlight'
			).toBe(true);
		}
	});

	it('draws every selected state with a 1px accent ring', () => {
		for (const path of SVELTE_FILES) {
			const text = readFileSync(path, 'utf8');
			expect(!text.includes('ring-2 ring-'), path + ' uses a 2px selection ring').toBe(true);
		}
	});

	it('uses the bits-ui anchor-width variable for select popups', () => {
		for (const path of SVELTE_FILES) {
			const text = readFileSync(path, 'utf8');
			expect(
				!text.includes('bits-select-trigger-width'),
				path + ' references the undefined bits-select-trigger-width variable'
			).toBe(true);
		}
	});

	it('keeps every block tag braced, so a branch is never read as text', () => {
		for (const path of SVELTE_FILES) {
			const text = readFileSync(path, 'utf8');
			expect(BARE_ELSE.test(text), path + ' has a block tag missing its brace').toBe(false);
		}
	});
});
