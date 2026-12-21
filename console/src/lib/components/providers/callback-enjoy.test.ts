import { render } from 'svelte/server';
import { addMessages, init } from 'svelte-i18n';
import { beforeAll, describe, expect, it } from 'vitest';

import en from '$lib/i18n/locales/en.json';

import CallbackEnjoy from './callback-enjoy.svelte';

beforeAll(() => {
	addMessages('en', en);
	init({ fallbackLocale: 'en', initialLocale: 'en' });
});

function markup(props: { ok: boolean; account?: string }): string {
	return render(CallbackEnjoy, { props }).body;
}

describe('the panel a settled login ends on', () => {
	it('says what worked, and names the account', () => {
		const body = markup({ ok: true, account: 'me@example.com' });
		expect(body).toContain('Enjoy');
		expect(body).toContain('me@example.com');
		expect(body).not.toContain('Try again later');
	});

	it('says what to do when it did not work', () => {
		const body = markup({ ok: false, account: '' });
		expect(body).toContain('Try again later');
		expect(body).toContain('again');
	});

	it('never promises an account it was not given', () => {
		expect(markup({ ok: true, account: '' })).not.toContain('undefined');
		expect(markup({ ok: false, account: 'stale@example.com' })).not.toContain('stale@example.com');
	});
});
