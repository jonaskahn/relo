import { api } from '$lib/api';
import type { Account, Provider } from '$lib/types';

/** A connection's unsaved account order, kept until a save succeeds or the operator cancels. */
export class AccountOrder {
	private connection = $state('');
	private draft = $state<Account[] | null>(null);
	busy = $state(false);
	error = $state('');

	/** Reads the draft for this connection, or its authoritative saved order. */
	accounts(providerID: string, accounts: Account[]): Account[] {
		if (this.connection === providerID && this.draft) return this.draft;
		return [...accounts].sort(
			(a, b) => (a.order_position ?? Infinity) - (b.order_position ?? Infinity)
		);
	}

	/** Reports whether this connection holds a local order to save or cancel. */
	dirty(providerID: string): boolean {
		return this.connection === providerID && this.draft !== null;
	}

	/** Moves one account without writing to the daemon. */
	move(providerID: string, accounts: Account[], index: number, direction: -1 | 1) {
		if (this.busy) return;
		const next = [...this.accounts(providerID, accounts)];
		const target = index + direction;
		if (index < 0 || index >= next.length || target < 0 || target >= next.length) return;
		[next[index], next[target]] = [next[target], next[index]];
		this.connection = providerID;
		this.draft = next;
		this.error = '';
	}

	/** Discards only the local ordering changes. */
	cancel() {
		if (this.busy) return;
		this.draft = null;
		this.error = '';
	}

	/** Saves manual routing and refreshes the authoritative state before closing the draft. */
	async save(providerID: string, onreload: (updated: Provider) => void | Promise<void>) {
		if (this.busy || !this.dirty(providerID) || !this.draft) return;
		this.busy = true;
		this.error = '';
		try {
			const updated = await api<Provider>(
				'/connections/' + encodeURIComponent(providerID) + '/account-order',
				{ method: 'PUT', body: JSON.stringify({ account_ids: this.draft.map((a) => a.id) }) }
			);
			await onreload(updated);
			this.draft = null;
		} catch (error) {
			this.error = error instanceof Error ? error.message : String(error);
		} finally {
			this.busy = false;
		}
	}
}
