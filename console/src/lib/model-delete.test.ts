import { describe, expect, it } from 'vitest';

import { modelDeleteCopy } from './model-delete';
import type { Model } from './types';

const t = (key: string, options?: Record<string, unknown>) =>
	key + (options ? ' ' + JSON.stringify(options) : '');

function model(patch: Partial<Model> = {}): Model {
	return { model_id: 'gpt-5', source: 'listing', group_refs: null, ...patch } as Model;
}

describe('modelDeleteCopy', () => {
	it('warns that a listed model returns on the next refresh', () => {
		expect(modelDeleteCopy(model(), t).body).toContain('deleteBodyListed');
	});

	it('uses the plain notice for a hand-added model', () => {
		expect(modelDeleteCopy(model({ source: 'manual' }), t).body).toContain('deleteBodyManual');
	});

	it('names the routes that block the delete', () => {
		expect(modelDeleteCopy(model({ group_refs: ['fast', 'cheap'] }), t).body).toContain(
			'"groups":"fast, cheap"'
		);
	});
});
