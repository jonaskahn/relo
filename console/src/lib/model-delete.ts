import type { Model } from './types';

/** The confirm dialog copy for deleting one model, including the routes that
 *  block it. A listed model says that a roster refresh will bring it back. */
export function modelDeleteCopy(
	model: Model,
	t: (key: string, options?: Record<string, unknown>) => string
): { title: string; body: string } {
	const labels = model.group_refs ?? [];
	const listed = model.source !== 'manual';
	if (labels.length > 0) {
		return {
			title: t('ui.pages.providersPage.models.deleteTitle', { values: { id: model.model_id } }),
			body: t('ui.pages.providersPage.models.deleteBlockedListed', {
				values: { groups: labels.join(', ') }
			})
		};
	}
	return {
		title: t('ui.pages.providersPage.models.deleteTitle', { values: { id: model.model_id } }),
		body: t(
			listed
				? 'ui.pages.providersPage.models.deleteBodyListed'
				: 'ui.pages.providersPage.models.deleteBodyManual'
		)
	};
}
