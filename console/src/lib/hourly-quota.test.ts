import { describe, expect, it } from 'vitest';
import { hourlyAllowance, hourlyUsage } from './provider-quota';
import { connectionDraft, connectionDirty } from './settings-form';
import { providerOf } from './provider-fixtures';
import type { QuotaWindow } from './types';

const windowOf = (patch: Partial<QuotaWindow> = {}): QuotaWindow => ({
	credential_id: 'a',
	connection_id: 'p',
	label: 'A',
	window: '5h',
	window_seconds: 18000,
	used_percent: 80,
	reset_at_ms: Date.now() + 3600000,
	source: 'probe',
	observed_at_ms: Date.now(),
	stale: false,
	...patch
});

describe('hourly quota policy', () => {
	it('uses hourly allowances, not money, pools, daily or unknown windows', () => {
		expect(hourlyAllowance(windowOf())).toBe(true);
		expect(hourlyAllowance(windowOf({ window_seconds: 0 }))).toBe(true);
		for (const patch of [
			{ sub: true },
			{ amount: 1 },
			{ currency: 'USD' },
			{ window_seconds: 86400 },
			{ window: '7d', window_seconds: 0 }
		]) {
			expect(hourlyAllowance(windowOf(patch))).toBe(false);
		}
	});
	it('uses the highest live hourly usage and retains stale observations', () => {
		expect(hourlyUsage([])).toBeNull();
		expect(
			hourlyUsage([windowOf({ used_percent: 60 }), windowOf({ used_percent: 90, stale: true })])
		).toBe(90);
		expect(hourlyUsage([windowOf({ rolled: true }), windowOf({ reset_at_ms: 1 })])).toBeNull();
		expect(hourlyAllowance(windowOf({ rolled: true }))).toBe(true);
	});
	it('defaults to compatibility and tracks both editable policy fields', () => {
		const provider = providerOf();
		const draft = connectionDraft(provider);
		expect(draft.quotaSwitchPercent).toBe('100');
		expect(draft.quotaSoftLimitAction).toBe('continue');
		expect(connectionDirty({ ...draft, quotaSwitchPercent: '80' }, provider)).toBe(true);
		expect(connectionDirty({ ...draft, quotaSoftLimitAction: 'stop' }, provider)).toBe(true);
		const saved = providerOf({ quota_switch_percent: 80, quota_soft_limit_action: 'stop' });
		expect(connectionDirty(connectionDraft(saved), saved)).toBe(false);
	});
});
