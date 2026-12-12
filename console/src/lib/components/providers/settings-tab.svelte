<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { t } from 'svelte-i18n';
	import Icon from '$lib/components/ui/icon.svelte';
	import { api } from '$lib/api';
	import { hourlyAllowance } from '$lib/provider-quota';
	import type { QuotaWindow } from '$lib/types';
	import { followFormatDefaults } from '$lib/provider-stepper';
	import {
		CALL_WAIT_PRESETS,
		RETRY_ATTEMPT_PRESETS,
		callWaitLabel,
		retryAttemptsLabel,
		DEFAULT_CALL_WAIT,
		DEFAULT_RETRY_ATTEMPTS
	} from '$lib/upstream-settings';
	import type { Provider, Settings, TemplateFormatOption, TemplateSettings } from '$lib/types';
	import Button from '$lib/components/ui/button.svelte';
	import Input from '$lib/components/ui/input.svelte';
	import Field from '$lib/components/ui/field.svelte';
	import FieldSwitch from '$lib/components/ui/field-switch.svelte';
	import Select from '$lib/components/ui/select.svelte';
	import SignInSettingsSection from './sign-in-settings-section.svelte';
	import FormatCards from './format-cards.svelte';
	import HeadersEditor from './headers-editor.svelte';
	import SettingsSection from './settings-section.svelte';
	import {
		baseURLMissing,
		connectionDirty,
		connectionDraft,
		rankInvalid,
		signInDirty,
		signInSection,
		templatePatch,
		type ConnectionDraft,
		type SignInDraft
	} from '$lib/settings-form';

	interface Props {
		provider: Provider;
		windows?: QuotaWindow[];
		quotaLoading?: boolean;
		quotaFailed?: boolean;
		allFormats: TemplateFormatOption[];
		onchanged: (updated: Provider) => void;
		onmodelschanged?: () => void;
	}

	let {
		provider,
		allFormats,
		onchanged,
		onmodelschanged,
		windows = [],
		quotaLoading = false,
		quotaFailed = false
	}: Props = $props();
	const quotaUnavailable = $derived(
		quotaLoading || quotaFailed || provider.counts.accounts < 2 || !windows.some(hourlyAllowance)
	);
	const quotaHint = $derived(
		quotaLoading
			? 'quotaLoading'
			: quotaFailed
				? 'quotaFailed'
				: provider.counts.accounts < 2
					? 'quotaAccounts'
					: !windows.some(hourlyAllowance)
						? 'quotaUndetected'
						: 'quotaHint'
	);

	const strategies = ['least-loaded', 'manual-order', 'round-robin', 'random'] as const;

	// The form holds a draft of the connection, seeded from the connection
	// itself. A re-fetch hands the pane a new row, and the key the pane mounts
	// this tab under throws that draft away with it — which is what tells the
	// form a re-fetch landed and what was being typed should be discarded.
	let draft = $state(untrack(() => connectionDraft(provider)));
	let globalSettings = $state<Settings | null>(null);
	let saving = $state(false);
	let notice = $state('');
	let failed = $state('');
	let saveAttempted = $state(false);
	let rankTouched = $state(false);
	let baseTouched = $state(false);
	let signInSaved = $state<SignInDraft | null>(null);
	let signInDraft = $state<SignInDraft>({ autoRefresh: true, toolCutoff: true, modelPrefixes: [] });
	let signInState = $state<'loading' | 'ready' | 'error'>('loading');
	let loadSeq = 0;

	const signIn = $derived(signInSection(provider.template_id));
	const formats = $derived(allFormats.length > 0 ? allFormats : fallbackFormats());
	const selected = $derived(formats.find((option) => option.format === draft.apiFormat) ?? null);
	const connectionChanged = $derived(connectionDirty(draft, provider));
	const signInChanged = $derived(signInSaved !== null && signInDirty(signInDraft, signInSaved));
	const dirty = $derived(connectionChanged || signInChanged);
	const rankError = $derived((rankTouched || saveAttempted) && rankInvalid(draft.rank));
	const baseError = $derived((baseTouched || saveAttempted) && baseURLMissing(draft.baseURL));

	$effect(() => {
		const id = provider.id;
		if (signInSection(provider.template_id) === null) return;
		void loadSignIn(id);
	});

	const proxyDescription = $derived(
		draft.useProxy && (globalSettings?.providers.proxy_pool.enabled ?? 0) === 0
			? $t('ui.pages.providersPage.settings.useProxyEmpty')
			: $t('ui.pages.providersPage.settings.useProxyHint')
	);
	const globalCallWait = $derived(globalSettings?.providers.timeout_seconds ?? DEFAULT_CALL_WAIT);
	const globalRetryAttempts = $derived(
		globalSettings?.providers.retry_attempts ?? DEFAULT_RETRY_ATTEMPTS
	);

	onMount(() => {
		let alive = true;
		void api<Settings>('/settings')
			.then((data) => {
				if (alive) globalSettings = data;
			})
			.catch(() => {
				if (alive) globalSettings = null;
			});
		return () => {
			alive = false;
		};
	});

	function fallbackFormats(): TemplateFormatOption[] {
		return [
			{
				format: provider.api_format,
				default_base_url: provider.base_url,
				key_header: provider.key_header,
				models_format: provider.models_format,
				label: provider.api_format
			}
		];
	}

	function strategyName(strategy: string): string {
		if (strategy === 'manual-order')
			return $t('ui.pages.providersPage.settings.strategyManualOrder');
		if (strategy === 'least-loaded')
			return $t('ui.pages.providersPage.settings.strategyLeastLoaded');
		if (strategy === 'round-robin') return $t('ui.pages.providersPage.settings.strategyRoundRobin');
		return $t('ui.pages.providersPage.settings.strategyRandom');
	}

	function chooseFormat(option: TemplateFormatOption) {
		const next = followFormatDefaults(selected, option, {
			baseURL: draft.baseURL,
			keyHeader: draft.keyHeader
		});
		draft.apiFormat = option.format;
		draft.baseURL = next.baseURL;
		draft.keyHeader = next.keyHeader;
	}

	function reset() {
		draft = connectionDraft(provider);
		if (signInSaved) signInDraft = { ...signInSaved };
		rankTouched = false;
		baseTouched = false;
		saveAttempted = false;
		notice = '';
		failed = '';
	}

	async function loadSignIn(id: string) {
		const seq = ++loadSeq;
		signInState = 'loading';
		try {
			const body = await api<TemplateSettings>(
				'/connections/' + encodeURIComponent(id) + '/template-settings'
			);
			if (seq !== loadSeq) return;
			signInSaved = {
				autoRefresh: body.auto_refresh,
				toolCutoff: body.tool_cutoff ?? true,
				modelPrefixes: [...(body.model_prefixes ?? [])]
			};
			signInDraft = { ...signInSaved, modelPrefixes: [...signInSaved.modelPrefixes] };
			signInState = 'ready';
		} catch {
			if (seq !== loadSeq) return;
			signInState = 'error';
		}
	}

	async function save() {
		saveAttempted = true;
		if (rankInvalid(draft.rank) || baseURLMissing(draft.baseURL)) return;
		const connection = connectionChanged;
		const patch = signInSaved ? templatePatch(signInDraft, signInSaved) : null;
		if (!connection && patch === null) return;
		saving = true;
		notice = '';
		failed = '';
		try {
			if (connection) {
				const updated = await api<Provider>('/connections/' + encodeURIComponent(provider.id), {
					method: 'PATCH',
					body: JSON.stringify(connectionBody(draft))
				});
				onchanged(updated);
			}
			if (patch !== null) {
				const saved = await api<TemplateSettings>(
					'/connections/' + encodeURIComponent(provider.id) + '/template-settings',
					{ method: 'PATCH', body: JSON.stringify(patch) }
				);
				signInSaved = {
					autoRefresh: saved.auto_refresh,
					toolCutoff: saved.tool_cutoff ?? signInDraft.toolCutoff,
					modelPrefixes: [...(saved.model_prefixes ?? signInDraft.modelPrefixes)]
				};
				signInDraft = { ...signInSaved, modelPrefixes: [...signInSaved.modelPrefixes] };
				if (patch.model_prefixes !== undefined) onmodelschanged?.();
			}
			notice = $t('ui.pages.providersPage.settings.saved');
			saveAttempted = false;
		} catch (error) {
			failed = error instanceof Error ? error.message : String(error);
		} finally {
			saving = false;
		}
	}

	function connectionBody(current: ConnectionDraft) {
		return {
			label: current.label,
			enabled: current.enabled,
			rank: Number(current.rank),
			pool_strategy: current.poolStrategy,
			quota_switch_percent: Number(current.quotaSwitchPercent),
			quota_soft_limit_action: current.quotaSoftLimitAction,
			use_proxy: current.useProxy,
			timeout_seconds: current.timeoutSeconds,
			retry_attempts: current.retryAttempts,
			switch_on_4xx: current.switchOn4xx,
			switch_on_5xx: current.switchOn5xx,
			api_format: current.apiFormat,
			base_url: current.baseURL,
			variables: current.variables,
			headers: current.headers,
			key_header: current.keyHeader
		};
	}
</script>

<div class="provider-settings flex flex-col py-5">
	<div class="settings-rows">
		<SettingsSection
			section="general"
			title={$t('ui.pages.providersPage.settings.general')}
			description={$t('ui.pages.providersPage.settings.generalDescription')}
		>
			<div class="flex flex-col gap-4">
				<Field id="settings-label" label={$t('ui.pages.providersPage.settings.label')}>
					<Input id="settings-label" class="max-sm:h-11" bind:value={draft.label} />
				</Field>
				<FieldSwitch
					id="settings-enabled"
					bind:checked={draft.enabled}
					label={$t('ui.pages.providersPage.settings.enabled')}
				/>
			</div>
		</SettingsSection>

		<SettingsSection
			section="routing"
			title={$t('ui.pages.providersPage.settings.routing')}
			description={$t('ui.pages.providersPage.settings.routingDescription')}
		>
			<div class="flex flex-col gap-4">
				<Field
					id="settings-rank"
					label={$t('ui.pages.providersPage.settings.rank')}
					hint={$t('ui.pages.providersPage.settings.rankHint')}
					error={rankError ? $t('ui.pages.providersPage.settings.rankInvalid') : ''}
				>
					<Input
						id="settings-rank"
						class="max-sm:h-11"
						inputmode="numeric"
						bind:value={draft.rank}
						aria-invalid={rankError ? true : undefined}
						aria-describedby={rankError ? 'settings-rank-error' : 'settings-rank-hint'}
						onblur={() => (rankTouched = true)}
					/>
				</Field>
				<FieldSwitch
					id="settings-use-proxy"
					bind:checked={draft.useProxy}
					label={$t('ui.pages.providersPage.settings.useProxy')}
					description={proxyDescription}
				/>
				<Field id="settings-strategy" label={$t('ui.pages.providersPage.settings.poolStrategy')}>
					<Select
						id="settings-strategy"
						class="max-sm:h-11"
						bind:value={draft.poolStrategy}
						options={strategies.map((strategy) => ({
							value: strategy,
							label: strategyName(strategy)
						}))}
					/>
				</Field>

				<Field
					id="settings-quota-percent"
					label={$t('ui.pages.providersPage.settings.quotaTitle')}
					hint={$t('ui.pages.providersPage.settings.' + quotaHint)}
				>
					<Select
						id="settings-quota-percent"
						bind:value={draft.quotaSwitchPercent}
						disabled={saving || quotaUnavailable}
						options={[60, 75, 80, 90, 95, 100].map((value) => ({
							value: String(value),
							label:
								value === 100 ? $t('ui.pages.providersPage.settings.quotaDefault') : value + '%'
						}))}
					/>
				</Field>
				<Field
					id="settings-quota-action"
					label={$t('ui.pages.providersPage.settings.quotaAction')}
					hint={$t('ui.pages.providersPage.settings.quotaActionHint')}
				>
					<Select
						id="settings-quota-action"
						bind:value={draft.quotaSoftLimitAction}
						disabled={saving || quotaUnavailable || draft.quotaSwitchPercent === '100'}
						options={[
							{ value: 'continue', label: $t('ui.pages.providersPage.settings.quotaContinue') },
							{ value: 'stop', label: $t('ui.pages.providersPage.settings.quotaStop') }
						]}
					/>
				</Field>
				{#if !quotaUnavailable && draft.quotaSwitchPercent !== '100'}
					<p role="status" class="text-sm text-muted-foreground">
						{$t('ui.pages.providersPage.settings.quotaSummary', {
							values: {
								percent: draft.quotaSwitchPercent,
								action: $t(
									'ui.pages.providersPage.settings.' +
										(draft.quotaSoftLimitAction === 'stop' ? 'quotaStop' : 'quotaContinue')
								)
							}
						})}
					</p>
				{/if}
				<FieldSwitch
					id="settings-switch-on-4xx"
					bind:checked={draft.switchOn4xx}
					label={$t('ui.pages.providersPage.settings.switchOn4xx')}
					description={$t('ui.pages.providersPage.settings.switchOn4xxHint')}
				/>
				<FieldSwitch
					id="settings-switch-on-5xx"
					bind:checked={draft.switchOn5xx}
					label={$t('ui.pages.providersPage.settings.switchOn5xx')}
					description={$t('ui.pages.providersPage.settings.switchOn5xxHint')}
				/>
			</div>
		</SettingsSection>

		<SettingsSection
			section="upstream"
			title={$t('ui.pages.providersPage.settings.waitTitle')}
			description={$t('ui.pages.providersPage.settings.waitDescription')}
		>
			<div class="flex flex-col gap-5">
				<div class="flex flex-col gap-2">
					<span class="text-sm">{$t('ui.pages.providersPage.settings.callWait')}</span>
					<div class="flex flex-wrap gap-2">
						<Button
							type="button"
							variant="chip"
							size="sm"
							aria-pressed={draft.timeoutSeconds === null}
							onclick={() => (draft.timeoutSeconds = null)}
						>
							{$t('ui.pages.providersPage.settings.callWaitUseGlobal', {
								values: { value: callWaitLabel(globalCallWait) }
							})}
						</Button>
						{#each CALL_WAIT_PRESETS as seconds (seconds)}
							<Button
								type="button"
								variant="chip"
								size="sm"
								aria-pressed={draft.timeoutSeconds === seconds}
								onclick={() => (draft.timeoutSeconds = seconds)}
							>
								{callWaitLabel(seconds)}
							</Button>
						{/each}
					</div>
					<p class="text-sm text-muted-foreground">
						{$t('ui.pages.providersPage.settings.callWaitHint')}
					</p>
				</div>

				<div class="flex flex-col gap-2">
					<span class="text-sm">{$t('ui.pages.providersPage.settings.retryWaits')}</span>
					<div class="flex flex-wrap gap-2">
						<Button
							type="button"
							variant="chip"
							size="sm"
							aria-pressed={draft.retryAttempts === null}
							onclick={() => (draft.retryAttempts = null)}
						>
							{$t('ui.pages.providersPage.settings.retryUseGlobal', {
								values: { value: retryAttemptsLabel(globalRetryAttempts) }
							})}
						</Button>
						{#each RETRY_ATTEMPT_PRESETS as attempts (attempts)}
							<Button
								type="button"
								variant="chip"
								size="sm"
								aria-pressed={draft.retryAttempts === attempts}
								onclick={() => (draft.retryAttempts = attempts)}
							>
								{retryAttemptsLabel(attempts)}
							</Button>
						{/each}
					</div>
					<p class="text-sm text-muted-foreground">
						{$t('ui.pages.providersPage.settings.retryWaitsHint')}
					</p>
				</div>
			</div>
		</SettingsSection>

		<SettingsSection
			section="advanced"
			title={$t('ui.pages.providersPage.settings.advanced')}
			description={$t('ui.pages.providersPage.settings.advancedDescription')}
		>
			<div class="flex min-h-0 flex-col gap-4 pt-1">
				{#if formats.length > 1}
					<div class="flex flex-col gap-1">
						<span class="text-sm">{$t('ui.pages.providersPage.settings.apiFormat')}</span>
						<FormatCards options={formats} value={draft.apiFormat} onchange={chooseFormat} />
					</div>
				{/if}
				<Field
					id="settings-base-url"
					label={$t('ui.pages.providersPage.settings.baseURL')}
					error={baseError ? $t('ui.pages.providersPage.settings.baseURLRequired') : ''}
				>
					<div class="flex items-center gap-2">
						<Input
							id="settings-base-url"
							class="mono-data max-sm:h-11"
							bind:value={draft.baseURL}
							aria-invalid={baseError ? true : undefined}
							aria-describedby={baseError ? 'settings-base-url-error' : undefined}
							onblur={() => (baseTouched = true)}
						/>
						{#if selected && draft.baseURL !== selected.default_base_url}
							<Button
								variant="outline"
								size="sm"
								class="max-sm:min-h-11"
								onclick={() => (draft.baseURL = selected?.default_base_url ?? draft.baseURL)}
							>
								<Icon name="refresh" size={14} />
								{$t('ui.pages.providersPage.settings.baseURLReset')}
							</Button>
						{/if}
					</div>
				</Field>
				{#if (provider.variable_defs ?? []).length > 0}
					<div class="flex flex-col gap-2">
						<span class="text-sm">{$t('ui.pages.providersPage.settings.variables')}</span>
						{#each provider.variable_defs ?? [] as variable (variable.name)}
							<Field id={'settings-var-' + variable.name} label={variable.label || variable.name}>
								{#if (variable.options ?? []).length > 0}
									<Select
										id={'settings-var-' + variable.name}
										class="max-sm:h-11"
										bind:value={draft.variables[variable.name]}
										options={(variable.options ?? []).map((option) => ({
											value: option,
											label: option
										}))}
									/>
								{:else}
									<Input
										id={'settings-var-' + variable.name}
										class="max-sm:h-11"
										placeholder={variable.placeholder}
										bind:value={draft.variables[variable.name]}
									/>
								{/if}
							</Field>
						{/each}
					</div>
				{/if}
				{#if provider.origin === 'custom'}
					<Field
						id="settings-key-header"
						label={$t('ui.pages.providersPage.settings.keyHeader')}
						hint={$t('ui.pages.providersPage.settings.keyHeaderHint')}
					>
						<Select
							id="settings-key-header"
							class="max-sm:h-11"
							bind:value={draft.keyHeader}
							options={[
								{ value: 'bearer', label: 'bearer' },
								{ value: 'x-api-key', label: 'x-api-key' },
								{ value: 'x-goog-api-key', label: 'x-goog-api-key' },
								{ value: 'api-key', label: 'api-key' },
								{ value: 'none', label: 'none' }
							]}
						/>
					</Field>
				{/if}
				<div class="flex flex-col gap-1">
					<span class="text-sm">{$t('ui.pages.providersPage.settings.headers')}</span>
					<HeadersEditor headers={draft.headers} onchange={(next) => (draft.headers = next)} />
				</div>
			</div>
		</SettingsSection>

		{#if signIn}
			<SettingsSection
				section="signin"
				title={$t(signIn.title)}
				description={$t(signIn.description)}
			>
				<SignInSettingsSection
					status={signInState}
					autoRefresh={signInDraft.autoRefresh}
					toolCutoff={signInDraft.toolCutoff}
					modelPrefixes={signInDraft.modelPrefixes}
					showAutoRefresh={signIn.showAutoRefresh}
					showPrefixes={signIn.showPrefixes}
					showToolCutoff={signIn.showToolCutoff}
					disabled={saving}
					onretry={() => void loadSignIn(provider.id)}
					onchange={(next) => (signInDraft = next)}
				/>
			</SettingsSection>
		{/if}
	</div>

	{#if failed}
		<p class="mt-3 text-sm text-destructive" role="alert">
			{$t('ui.pages.providersPage.settings.saveFailed', { values: { detail: failed } })}
		</p>
	{/if}
	{#if notice}
		<p class="mt-3 text-sm text-muted-foreground" role="status">{notice}</p>
	{/if}

	{#if dirty}
		<div class="settings-savebar" data-savebar>
			<p class="text-sm">{$t('ui.pages.providersPage.settings.unsaved')}</p>
			<div class="flex items-center gap-2">
				<Button variant="ghost" size="sm" class="max-sm:min-h-11" onclick={reset}>
					<Icon name="refresh" size={14} />
					{$t('ui.pages.providersPage.settings.reset')}
				</Button>
				<Button size="sm" class="max-sm:min-h-11" disabled={saving} onclick={save}>
					<Icon name={saving ? 'loader' : 'check'} size={14} spin={saving} />
					{$t(
						saving
							? 'ui.pages.providersPage.settings.saving'
							: 'ui.pages.providersPage.settings.save'
					)}
				</Button>
			</div>
		</div>
	{/if}
</div>
