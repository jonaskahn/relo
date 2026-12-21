#!/usr/bin/env node
import { readFileSync, readdirSync, mkdirSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = fileURLToPath(new URL('.', import.meta.url));
const snapshot = JSON.parse(readFileSync(resolve(here, '../../.dev/cache/modelsdev.json'), 'utf8'));
const output = resolve(here, '../static/provider-logos');
const manifest = resolve(here, '../src/lib/provider-logo-ids.json');
const source = 'https://models.dev/logos';

async function svg(url) {
	const response = await fetch(url);
	if (!response.ok) throw new Error(`${response.status} ${url}`);
	const body = await response.text();
	if (!body.trimStart().startsWith('<svg')) throw new Error(`Not an SVG: ${url}`);
	return body;
}

const fallback = await svg(`${source}/relo-unknown-provider-logo.svg`);
const ids = snapshot.providers.map((provider) => provider.id);
mkdirSync(output, { recursive: true });

let downloaded = 0;
let missing = 0;
const available = readdirSync(output)
	.filter((name) => name.endsWith('.svg'))
	.map((name) => name.slice(0, -'.svg'.length));

const keepCommitted = new Set(['kilo', 'orcarouter']);
for (let start = 0; start < ids.length; start += 12) {
	await Promise.all(
		ids.slice(start, start + 12).map(async (id) => {
			if (keepCommitted.has(id)) return;
			try {
				const path = id === 'alibaba' ? `labs/${id}` : id;
				const body = await svg(`${source}/${path}.svg`);
				if (body === fallback) {
					missing++;
					return;
				}
				writeFileSync(resolve(output, `${id}.svg`), body);
				available.push(id);
				downloaded++;
			} catch (error) {
				console.error(`Logo ${id}: ${error instanceof Error ? error.message : String(error)}`);
				missing++;
			}
		})
	);
}
writeFileSync(manifest, JSON.stringify(available.sort()) + '\n');
console.log(`Downloaded ${downloaded} logos; ${missing} providers use the fallback.`);
