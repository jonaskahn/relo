import { describe, expect, it } from 'vitest';

import { isSunsetConnection, sunsetNoticeKey } from './provider-sunset';

describe('isSunsetConnection', () => {
	it('marks the Antigravity connection closed at the vendor', () => {
		expect(isSunsetConnection('google-antigravity')).toBe(true);
	});

	it('leaves every other connection open', () => {
		expect(isSunsetConnection('claude')).toBe(false);
		expect(isSunsetConnection('openai-codex')).toBe(false);
		expect(isSunsetConnection('grok')).toBe(false);
	});
});

describe('sunsetNoticeKey', () => {
	it('names the notice for a closed connection', () => {
		expect(sunsetNoticeKey('google-antigravity')).toBe('ui.pages.providersPage.banner.sunset');
	});

	it('names no notice for an open one', () => {
		expect(sunsetNoticeKey('claude')).toBe('');
	});
});
