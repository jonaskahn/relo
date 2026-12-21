import { describe, expect, it } from 'vitest';

import { session } from './session.svelte';

describe('session', () => {
	it('assumes the daemon asks for a sign-in until it says otherwise', () => {
		expect(session.loginRequired).toBe(true);
	});

	it('takes the daemon at its word', () => {
		session.setLoginRequired(false);
		expect(session.loginRequired).toBe(false);
		session.setLoginRequired(true);
		expect(session.loginRequired).toBe(true);
	});
});
