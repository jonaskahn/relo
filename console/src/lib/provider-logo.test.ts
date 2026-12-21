import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import logoIds from './provider-logo-ids.json';
import { providerLogoPaths } from './provider-logo-paths';
import {
	logoPathTransform,
	providerLogoIsColored,
	providerLogoPath,
	providerLogoSrc,
	providerMonogram
} from './provider-logo';
import type { LogoPath } from './provider-logo-paths';

const directory = resolve(import.meta.dirname, '../../static/provider-logos');

describe('providerLogoSrc', () => {
	it('resolves a sign-in id through its logo alias', () => {
		expect(providerLogoSrc('claude')).toBe('/provider-logos/anthropic.svg');
		expect(providerLogoSrc('grok')).toBe('/provider-logos/xai.svg');
		expect(providerLogoSrc('openai-codex')).toBe('/provider-logos/openai.svg');
	});

	it('resolves a hand-committed mark by its provider id', () => {
		expect(providerLogoSrc('teamorouter')).toBe('/provider-logos/teamorouter.svg');
	});

	it('resolves the project-supplied OpenDesign mark', () => {
		expect(providerLogoSrc('open-design')).toBe('/provider-logos/open-design.svg');
	});

	it('resolves the supplied Experiential mark as monochrome geometry', () => {
		expect(providerLogoSrc('experiential')).toBe('/provider-logos/experiential.svg');
		expect(providerLogoIsColored('experiential')).toBe(false);
		const body = readFileSync(resolve(directory, 'experiential.svg'), 'utf8');
		expect(body).toContain('viewBox="0 0 2200 2200"');
		expect(body).toContain('fill="currentColor"');
		expect(body).toContain('transform="translate(0,2200) scale(0.1,-0.1)"');
		expect(body.match(/<path\b/g)).toHaveLength(2);
	});

	it('resolves the OpenKodo mark as monochrome geometry', () => {
		expect(providerLogoSrc('openkodo')).toBe('/provider-logos/openkodo.svg');
		expect(providerLogoIsColored('openkodo')).toBe(false);
		const body = readFileSync(resolve(directory, 'openkodo.svg'), 'utf8');
		expect(body).toContain('stroke="currentColor"');
		expect(body).toContain('fill="currentColor"');
		expect(body).not.toContain('<rect');
		expect(body).not.toMatch(/#[0-9a-fA-F]{3,6}/);
	});

	it('resolves the keyless Kilo lane through the gateway mark', () => {
		expect(providerLogoSrc('kilo-free')).toBe('/provider-logos/kilo.svg');
	});

	it('returns null when that id has no logo file', () => {
		expect(providerLogoSrc('not-a-provider')).toBeNull();
	});

	it('names a mark that is actually on disk', () => {
		for (const id of logoIds) {
			expect(readFileSync(resolve(directory, `${id}.svg`), 'utf8')).toBeTruthy();
		}
	});

	it('leaves every mark maskable apart from the declared coloured ones', () => {
		expect(logoIds.filter((id) => providerLogoIsColored(id)).sort()).toEqual([
			'302ai',
			'atomic-chat'
		]);
	});

	it('draws OrcaRouter from a maskable vector, not the models.dev raster', () => {
		const body = readFileSync(resolve(directory, 'orcarouter.svg'), 'utf8');
		expect(body).toContain('viewBox="0 0 98 98"');
		expect(body).not.toContain('data:image');
		expect(providerLogoIsColored('orcarouter')).toBe(false);
	});

	it('paints every generated mark in one ink', () => {
		for (const id of Object.keys(providerLogoPaths)) {
			if (providerLogoIsColored(id)) continue;
			const body = readFileSync(resolve(directory, `${id}.svg`), 'utf8');
			const inks = body.match(/(?:fill|stroke)="(?!none|currentColor|url\()[^"]*"/g) ?? [];
			expect(inks, id).toEqual([]);
		}
	});

	it('leaves no full-canvas plate behind a maskable mark', () => {
		for (const id of logoIds) {
			if (providerLogoIsColored(id)) continue;
			const body = readFileSync(resolve(directory, `${id}.svg`), 'utf8');
			const box = body
				.match(/viewBox="([^"]+)"/)?.[1]
				.trim()
				.split(/\s+/)
				.map(Number);
			if (!box) continue;
			const [, , w, h] = box;
			const norm = (d: string) => d.replace(/[\s,]/g, '').toUpperCase();
			const plate = new RegExp(`^M0\\.?0*H${w}\\.?0*V${h}\\.?0*(?:H0\\.?0*)?Z$`);
			const plates = [...body.matchAll(/ d="([^"]+)"/g)]
				.map((m) => m[1])
				.filter((d) => plate.test(norm(d)))
				.map((d) => norm(d));
			expect(plates, id).toEqual([]);
		}
	});

	it('paints every maskable mark in currentColor', () => {
		for (const id of logoIds) {
			if (providerLogoIsColored(id)) continue;
			const body = readFileSync(resolve(directory, `${id}.svg`), 'utf8').replace(
				/<defs>[\s\S]*?<\/defs>/g,
				''
			);
			const inks = body.match(/(?:fill|stroke)="(?!none|currentColor|url\()[^"]*"/g) ?? [];
			expect(inks, id).toEqual([]);
		}
	});
});

describe('providerLogoPath', () => {
	it('carries the geometry for a mark the chart draws itself', () => {
		expect(providerLogoPath('ollama')?.d.join('')).toContain('M');
		expect(providerLogoPath('opencode-free')?.viewBox).toBe('0 0 24 24');
	});

	it('keeps every path of a mark the icon set draws in pieces', () => {
		expect(providerLogoPath('openclaw')?.d.length).toBe(5);
		expect(providerLogoPath('upstage')?.d.length).toBe(11);
		for (const id of ['openclaw', 'upstage', 'devin', 'azure-openai']) {
			const mark = providerLogoPath(id);
			expect(mark, id).not.toBeNull();
			for (const segment of mark!.d) expect(segment, id).toMatch(/^M/);
		}
	});

	it('resolves an aliased id', () => {
		expect(providerLogoPath('claude')).toBeNull();
		expect(providerLogoSrc('claude')).toBe('/provider-logos/anthropic.svg');
	});

	it('draws the DeepSeek account with the vendor mark', () => {
		expect(providerLogoSrc('deepseek-account')).toBe('/provider-logos/deepseek.svg');
	});

	it('is null for an id with no mark', () => {
		expect(providerLogoPath('litellm')).toBeNull();
	});

	it('carries no geometry for a mark that is only a file', () => {
		expect(providerLogoPath('anthropic')).toBeNull();
	});

	it('covers the ids models.dev publishes no mark for', () => {
		for (const id of [
			'nous',
			'command-code',
			'kiro',
			'qwen',
			'iflow',
			'devin',
			'azure-openai',
			'ollama',
			'vllm',
			'lm-studio',
			'opencode-free',
			'alibaba-token-plan-cn',
			'chutes',
			'cline-pass',
			'gmicloud',
			'morph',
			'sakana',
			'upstage',
			'codex',
			'claude-code',
			'grok-build',
			'cline',
			'openclaw',
			'dsh',
			'mcode'
		]) {
			expect(providerLogoSrc(id), id).not.toBeNull();
			expect(providerLogoPath(id), id).not.toBeNull();
		}
	});

	it('leaves a project-supplied mark as a file the chart cannot inline', () => {
		for (const id of [
			'hermes',
			'pi',
			'omp',
			'open-design',
			'orcarouter',
			'other',
			'shared',
			'google-antigravity',
			'zcode',
			'raycast',
			'codebuddy'
		]) {
			expect(providerLogoSrc(id), id).not.toBeNull();
			expect(providerLogoPath(id), id).toBeNull();
		}
	});

	it('leaves the ids no icon set publishes on the monogram', () => {
		for (const id of [
			'aki-io',
			'bee',
			'cortecs',
			'crof',
			'hpc-ai',
			'iteracompute',
			'litellm',
			'mixlayer',
			'pareto',
			'regolo-ai',
			'requesty',
			'sap-ai-core',
			'sarvam',
			'stackit',
			'synthetic'
		]) {
			expect(providerLogoSrc(id), id).toBeNull();
			expect(providerLogoPath(id), id).toBeNull();
		}
	});

	it('gives Google Antigravity its own mark rather than the vendor mark', () => {
		expect(providerLogoSrc('google-antigravity')).toBe('/provider-logos/google-antigravity.svg');
	});

	it('gives a coding agent its own mark rather than its vendor mark', () => {
		expect(providerLogoSrc('codex')).toBe('/provider-logos/codex.svg');
		expect(providerLogoSrc('claude-code')).toBe('/provider-logos/claude-code.svg');
		expect(providerLogoSrc('grok-build')).toBe('/provider-logos/grok-build.svg');
		expect(providerLogoSrc('claude-desktop')).toBe('/provider-logos/anthropic.svg');
		expect(providerLogoSrc('codebuddy')).toBe('/provider-logos/codebuddy.svg');
	});

	it('sets the Pi glyph inside the ring for Oh My Pi', () => {
		const body = readFileSync(resolve(directory, 'omp.svg'), 'utf8');
		expect(body).toContain('<circle');
		expect(body).toContain('scale(0.6)');
		const pi = readFileSync(resolve(directory, 'pi.svg'), 'utf8');
		expect(body).toContain(pi.match(/d="([^"]+)"/)![1]);
	});
});

describe('providerMonogram', () => {
	it('uses the first letters of two words, else the first two characters', () => {
		expect(providerMonogram('Claude API')).toBe('CA');
		expect(providerMonogram('Grok')).toBe('GR');
	});
});

describe('logoPathTransform', () => {
	function pathOf(id: string): LogoPath {
		const path = providerLogoPath(id);
		if (!path) throw new Error('no mark for ' + id);
		return path;
	}

	/** Where a transform puts a point. */
	function placed(transform: string, x: number, y: number): { x: number; y: number } {
		const numbers = (transform.match(/-?\d*\.?\d+(?:e[-+]?\d+)?/gi) ?? []).map(Number);
		const [cx, cy, scale, dx, dy] = numbers;
		return { x: cx + scale * (x + dx), y: cy + scale * (y + dy) };
	}

	it('centres the geometry on the point', () => {
		const path = pathOf('opencode-free');
		const transform = logoPathTransform(path, 100, 50, 20);
		const centre = placed(transform, path.width / 2, path.height / 2);

		expect(centre.x).toBeCloseTo(100);
		expect(centre.y).toBeCloseTo(50);
	});

	it('keeps a mark that is not square inside its box', () => {
		const path = pathOf('chutes');
		const transform = logoPathTransform(path, 10, 20, 26);
		const corner = placed(transform, 0, 0);
		const edge = placed(transform, path.width, path.height);

		expect(corner.x).toBeGreaterThanOrEqual(-3.01);
		expect(edge.x).toBeLessThanOrEqual(23.01);
		expect(placed(transform, path.width / 2, path.height / 2).y).toBeCloseTo(20);
	});
});
