import type { Provider, TemplateFormatOption } from '$lib/types';

/** The connection form before it is saved. */
export interface ConnectionDraft {
	label: string;
	enabled: boolean;
	rank: string;
	poolStrategy: string;
	quotaSwitchPercent: string;
	quotaSoftLimitAction: string;
	useProxy: boolean;
	// timeoutSeconds and retryAttempts are the connection's own provider waits;
	// null means the connection uses the global value.
	timeoutSeconds: number | null;
	retryAttempts: number | null;
	// switchOn4xx and switchOn5xx move a request to another account of this
	// connection after a status the relay does not always retry.
	switchOn4xx: boolean;
	switchOn5xx: boolean;
	apiFormat: string;
	baseURL: string;
	variables: Record<string, string>;
	headers: Record<string, string>;
	keyHeader: string;
}

/** The sign-in choices stored beside the connection, for a template that stores them: the token
 *  renewal every sign-in has, and the model families its roster keeps. Whether a model is
 *  published twice, at 200K and at 1M, follows from the model itself, so no stored choice
 *  governs it. */
export interface SignInDraft {
	autoRefresh: boolean;
	toolCutoff: boolean;
	modelPrefixes: string[];
}

/** The settings section one sign-in template shows. */
export interface SignInSection {
	title: string;
	description: string;
	showAutoRefresh: boolean;
	showPrefixes: boolean;
	showToolCutoff: boolean;
}

/** Names the section a connection's settings tab shows for its sign-in template, or null for a
 *  template that stores no sign-in choices. */
export function signInSection(templateID: string): SignInSection | null {
	switch (templateID) {
		case 'claude':
			return {
				title: 'ui.pages.providersPage.settings.claudeTitle',
				description: 'ui.pages.providersPage.settings.claudeDescription',
				showAutoRefresh: true,
				showPrefixes: false,
				showToolCutoff: false
			};
		case 'openai-codex':
			return {
				title: 'ui.pages.providersPage.settings.chatgptTitle',
				description: 'ui.pages.providersPage.settings.chatgptDescription',
				showAutoRefresh: true,
				showPrefixes: false,
				showToolCutoff: false
			};
		case 'google-antigravity':
			return {
				title: 'ui.pages.providersPage.settings.antigravityTitle',
				description: 'ui.pages.providersPage.settings.antigravityDescription',
				showAutoRefresh: true,
				showPrefixes: true,
				showToolCutoff: false
			};
		case 'grok':
			return {
				title: 'ui.pages.providersPage.settings.grokTitle',
				description: 'ui.pages.providersPage.settings.grokDescription',
				showAutoRefresh: true,
				showPrefixes: false,
				showToolCutoff: false
			};
		case 'opencode-free':
			return {
				title: 'ui.pages.providersPage.settings.opencodeFreeTitle',
				description: 'ui.pages.providersPage.settings.opencodeFreeDescription',
				showAutoRefresh: false,
				showPrefixes: false,
				showToolCutoff: true
			};
		default:
			return null;
	}
}

/** Reports whether the endpoint disclosure should be open on first paint: custom connections, or
 *  a saved value that is not the default. */
export function startsAdvanced(provider: Provider, formats: TemplateFormatOption[]): boolean {
	if (provider.origin === 'custom') return true;
	const selected = formats.find((option) => option.format === provider.api_format);
	if (selected && provider.base_url !== selected.default_base_url) return true;
	if (Object.keys(provider.headers ?? {}).length > 0) return true;
	return Object.values(provider.variables ?? {}).some((value) => value !== '');
}

/** A connection's editable fields as the settings form holds them. */
export function connectionDraft(provider: Provider): ConnectionDraft {
	return {
		label: provider.label,
		enabled: provider.enabled,
		rank: String(provider.rank),
		poolStrategy: provider.pool_strategy,
		quotaSwitchPercent: String(provider.quota_switch_percent ?? 100),
		quotaSoftLimitAction: provider.quota_soft_limit_action ?? 'continue',
		useProxy: provider.use_proxy,
		timeoutSeconds: provider.timeout_seconds ?? null,
		retryAttempts: provider.retry_attempts ?? null,
		switchOn4xx: provider.switch_on_4xx,
		switchOn5xx: provider.switch_on_5xx,
		apiFormat: provider.api_format,
		baseURL: provider.base_url,
		variables: { ...provider.variables },
		headers: { ...provider.headers },
		keyHeader: provider.key_header
	};
}

/** Reports whether the form still differs from the stored connection. */
export function connectionDirty(draft: ConnectionDraft, provider: Provider): boolean {
	const current = connectionDraft(provider);
	return (
		draft.label !== current.label ||
		draft.enabled !== current.enabled ||
		draft.rank !== current.rank ||
		draft.poolStrategy !== current.poolStrategy ||
		draft.quotaSwitchPercent !== current.quotaSwitchPercent ||
		draft.quotaSoftLimitAction !== current.quotaSoftLimitAction ||
		draft.useProxy !== current.useProxy ||
		draft.timeoutSeconds !== current.timeoutSeconds ||
		draft.retryAttempts !== current.retryAttempts ||
		draft.switchOn4xx !== current.switchOn4xx ||
		draft.switchOn5xx !== current.switchOn5xx ||
		draft.apiFormat !== current.apiFormat ||
		draft.baseURL !== current.baseURL ||
		JSON.stringify(draft.variables) !== JSON.stringify(current.variables) ||
		JSON.stringify(draft.headers) !== JSON.stringify(current.headers) ||
		draft.keyHeader !== current.keyHeader
	);
}

/** Reports whether the sign-in fields still differ from what is stored. */
export function signInDirty(draft: SignInDraft, saved: SignInDraft): boolean {
	return (
		draft.autoRefresh !== saved.autoRefresh ||
		draft.toolCutoff !== saved.toolCutoff ||
		JSON.stringify(draft.modelPrefixes) !== JSON.stringify(saved.modelPrefixes)
	);
}

/** Parses a comma list of model prefixes into the names a roster keeps. */
export function parsePrefixes(raw: string): string[] {
	const seen = new Set<string>();
	for (const part of raw.split(',')) {
		const trimmed = part.trim().toLowerCase();
		if (trimmed === '' || trimmed.includes(' ') || trimmed.includes('\t')) continue;
		seen.add(trimmed);
	}
	return [...seen];
}

/** Formats model prefixes for the settings input. */
export function formatPrefixes(prefixes: string[]): string {
	return (prefixes ?? []).join(', ');
}

/** Reports a rank that is not a whole number. */
export function rankInvalid(rank: string): boolean {
	return !/^-?\d+$/.test(rank.trim());
}

/** Reports an empty endpoint. */
export function baseURLMissing(baseURL: string): boolean {
	return baseURL.trim() === '';
}

/** Names only the sign-in choices that changed. */
export function templatePatch(
	draft: SignInDraft,
	saved: SignInDraft
): { auto_refresh?: boolean; tool_cutoff?: boolean; model_prefixes?: string[] } | null {
	const patch: { auto_refresh?: boolean; tool_cutoff?: boolean; model_prefixes?: string[] } = {};
	if (draft.autoRefresh !== saved.autoRefresh) patch.auto_refresh = draft.autoRefresh;
	if (draft.toolCutoff !== saved.toolCutoff) patch.tool_cutoff = draft.toolCutoff;
	if (JSON.stringify(draft.modelPrefixes) !== JSON.stringify(saved.modelPrefixes)) {
		patch.model_prefixes = [...draft.modelPrefixes];
	}
	return Object.keys(patch).length === 0 ? null : patch;
}
