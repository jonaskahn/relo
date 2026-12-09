import { describe, expect, it, vi, beforeEach } from 'vitest';
import { AccountOrder } from '$lib/account-order.svelte';
import { accountOf, providerOf } from '$lib/provider-fixtures';
import { api } from '$lib/api';

vi.mock('$lib/api', () => ({ api: vi.fn() }));
const accounts = [accountOf({ id: 'a' }), accountOf({ id: 'b' })];
beforeEach(() => vi.resetAllMocks());

describe('account ordering draft', () => {
	it('moves locally, leaves props intact, respects boundaries, and cancels', () => {
		const order = new AccountOrder();
		order.move('p', accounts, 0, -1);
		order.move('p', accounts, 1, 1);
		expect(order.dirty('p')).toBe(false);
		order.move('p', accounts, 1, -1);
		expect(order.accounts('p', accounts).map((a) => a.id)).toEqual(['b', 'a']);
		expect(accounts.map((a) => a.id)).toEqual(['a', 'b']);
		expect(order.dirty('p')).toBe(true);
		expect(order.dirty('other')).toBe(false);
		expect(order.accounts('other', accounts)).toEqual(accounts);
		order.cancel();
		expect(order.accounts('p', accounts)).toEqual(accounts);
		expect(api).not.toHaveBeenCalled();
	});
	it('sorts saved positions stably and leaves new accounts at the end', () => {
		const rows = [
			accountOf({ id: 'new' }),
			accountOf({ id: 'a', order_position: 2 }),
			accountOf({ id: 'b', order_position: 1 }),
			accountOf({ id: 'newer', order_position: null })
		];
		expect(new AccountOrder().accounts('p', rows).map((a) => a.id)).toEqual([
			'b',
			'a',
			'new',
			'newer'
		]);
	});
	it('saves the complete list then refreshes before discarding the draft', async () => {
		const order = new AccountOrder();
		const updated = providerOf({ pool_strategy: 'manual-order' });
		vi.mocked(api).mockResolvedValue(updated);
		order.move('p', accounts, 0, 1);
		const reload = vi.fn(async () => {
			expect(order.busy).toBe(true);
			expect(order.dirty('p')).toBe(true);
		});
		await order.save('p', reload);
		expect(api).toHaveBeenCalledWith('/connections/p/account-order', {
			method: 'PUT',
			body: JSON.stringify({ account_ids: ['b', 'a'] })
		});
		expect(reload).toHaveBeenCalledWith(updated);
		expect(order.dirty('p')).toBe(false);
		expect(order.busy).toBe(false);
	});
	it('retains a failed draft for retry and blocks conflicting actions during save', async () => {
		const order = new AccountOrder();
		order.move('p', accounts, 0, 1);
		let reject!: (error: Error) => void;
		vi.mocked(api).mockImplementation(
			() =>
				new Promise((_resolve, fail) => {
					reject = fail;
				})
		);
		const save = order.save('p', vi.fn());
		order.cancel();
		order.move('p', accounts, 0, 1);
		await order.save('p', vi.fn());
		expect(api).toHaveBeenCalledTimes(1);
		expect(order.accounts('p', accounts).map((a) => a.id)).toEqual(['b', 'a']);
		reject(new Error('Reload accounts'));
		await save;
		expect(order.error).toBe('Reload accounts');
		expect(order.dirty('p')).toBe(true);
		expect(order.busy).toBe(false);
	});
});
