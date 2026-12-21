import { describe, expect, it } from 'vitest';

import { isExperimentalConnection } from './provider-experimental';

describe('isExperimentalConnection', () => {
	it('marks the keyless Kilo lane experimental', () => {
		expect(isExperimentalConnection('kilo-free')).toBe(true);
	});

	it('leaves every other lane unchipped', () => {
		expect(isExperimentalConnection('opencode-free')).toBe(false);
		expect(isExperimentalConnection('openai')).toBe(false);
		expect(isExperimentalConnection('anthropic')).toBe(false);
	});

	it('leaves the metered Kilo connection unchipped', () => {
		expect(isExperimentalConnection('kilo')).toBe(false);
	});
});
