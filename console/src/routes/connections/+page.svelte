<script lang="ts">
	import { afterNavigate, replaceState } from '$app/navigation';
	import { onDestroy, onMount } from 'svelte';
	import { t } from 'svelte-i18n';
	import { toast } from 'svelte-sonner';
	import { api } from '$lib/api';
	import FreeConsentDialog from '$lib/components/providers/free-consent-dialog.svelte';
	import {
		connectionsViewQuery,
		linkedProviderId,
		readConnectionsView,
		type ConnectionsViewName
	} from '$lib/connections-view';
	import type {
		Account,
		CatalogRefreshResult,
		Model,
		ModelsDevState,
		Provider,
		ProviderTemplate,
		ProviderTemplatesResponse,
		QuotaWindow
	} from '$lib/types';
	import Button from '$lib/components/ui/button.svelte';
	import Icon from '$lib/components/ui/icon.svelte';
	import PageHeader from '$lib/components/ui/page-header.svelte';
	import ProviderPane from '$lib/components/providers/provider-pane.svelte';
	import ConnectionsOverview from '$lib/components/providers/connections-overview.svelte';
	import ModelList from '$lib/components/providers/model-list.svelte';
	import ScrollToTop from '$lib/components/ui/scroll-to-top.svelte';
	import AddProviderStepper from '$lib/components/providers/add/add-provider-stepper.svelte';
	import { API_FORMATS } from '$lib/catalog';
	import {
		EMPTY_MODEL_FILTERS,
		type ModelFilters,
		type ModelLabelFilter
	} from '$lib/model-filters';
	import {
		connectionCards,
		groupAccountsByConnection,
		groupQuotaByConnection
	} from '$lib/provider-quota';
	import { coalesceReload } from '$lib/refresh';
	import { subscribe } from '$lib/sse';

	let providers = $state<Provider[]>([]);
	let templates = $state<ProviderTemplate[]>([]);
	let modelsdev = $state<ModelsDevState | null>(null);
	let loading = $state(true);
	let failed = $state('');
	let updating = $state(false);

	let selectedId = $state('');
	let view = $state<ConnectionsViewName>('provider');
	let tab = $state('models');
	let paneOpen = $state(false);
	let addOpen = $state(false);
	let modelLabel = $state<ModelLabelFilter>('all');
	let allFilters = $state<ModelFilters>({ ...EMPTY_MODEL_FILTERS });

	let allModels = $state<Model[]>([]);
	let allTotal = $state(0);
	let allLoading = $state(false);
	let allFailed = $state('');
	const allPageSize = 200;

	let accounts = $state<Account[]>([]);
	let quotaWindows = $state<QuotaWindow[]>([]);
	let quotaLoading = $state(true);
	let quotaFailed = $state(false);
	let unsubscribeQuota: (() => void) | undefined;
	const reloadQuota = coalesceReload(() => loadQuota());

	const accountsByConnection = $derived(groupAccountsByConnection(accounts));
	const quotaByConnection = $derived(groupQuotaByConnection(quotaWindows));
	const cards = $derived(connectionCards(providers, accountsByConnection, quotaByConnection));

	async function loadQuota() {
		quotaLoading = true;
		quotaFailed = false;
		try {
			const [accountList, windows] = await Promise.all([
				api<{ items: Account[] }>('/accounts'),
				api<{ items: QuotaWindow[] }>('/activity/quota')
			]);
			accounts = accountList.items ?? [];
			quotaWindows = windows.items ?? [];
		} catch {
			quotaFailed = true;
		} finally {
			quotaLoading = false;
		}
	}

	const selected = $derived(providers.find((provider) => provider.id === selectedId) ?? null);
	const providerLabels = $derived(
		Object.fromEntries(providers.map((provider) => [provider.id, provider.label]))
	);

	onMount(() => {
		readURL();
		void load();
		void loadQuota();
		unsubscribeQuota = subscribe('quota', () => reloadQuota.schedule());
		void readCatalog();
	});

	onDestroy(() => {
		unsubscribeQuota?.();
		reloadQuota.cancel();
	});

	afterNavigate(() => {
		readURL();
		if (addOpen && templates.length === 0) void readCatalog();
		if (view === 'provider') {
			selectedId = linkedProviderId(
				selectedId,
				providers.map((provider) => provider.id),
				!loading
			);
		}
	});

	function readURL() {
		if (typeof window === 'undefined') return;
		const state = readConnectionsView(window.location.search);
		view = state.view;
		tab = state.tab;
		if (state.selectedId !== '') selectedId = state.selectedId;
		paneOpen = state.paneOpen;
		addOpen = state.addOpen;
		if (state.addOpen) addPreset = '';
	}

	// replaceState keeps the URL honest without adding history entries for
	// every card an operator clicks past.
	function writeURL() {
		if (typeof window === 'undefined') return;
		const query = connectionsViewQuery({ view, tab, selectedId, paneOpen, addOpen });
		replaceState(query === '' ? '/connections' : '/connections?' + query, {});
	}

	// Closing the flow takes the flag that asked for it back out of the URL, so
	// returning to the same page later does not open it again on its own.
	function closeAddFlow() {
		addPreset = '';
		void refreshProviders();
		if (new URLSearchParams(window.location.search).get('add') === '1') writeURL();
	}

	async function load() {
		loading = true;
		failed = '';
		try {
			const data = await api<{ items: Provider[] }>('/connections');
			applyProviders(data.items ?? []);
			if (view === 'models') await loadAllModels(true);
		} catch (error) {
			failed = error instanceof Error ? error.message : String(error);
		} finally {
			loading = false;
			writeURL();
		}
	}

	// The selection stays on a connection that still exists.
	function applyProviders(items: Provider[]) {
		providers = items;
		if (view === 'provider' && (selectedId === '' || !providers.some((p) => p.id === selectedId))) {
			selectedId = providers[0]?.id ?? '';
		}
	}

	// A connection just saved appears and one a discarded sign-in left behind
	// disappears, without reloading the templates, the all-models paging, or the
	// loading state the whole page would flash.
	async function refreshProviders() {
		try {
			const data = await api<{ items: Provider[] }>('/connections');
			applyProviders(data.items ?? []);
		} catch (error) {
			failed = error instanceof Error ? error.message : String(error);
		}
	}

	let freeEnabled = $state(false);
	let freeConsentOpen = $state(false);
	let freeBusy = $state(false);

	async function loadCatalog() {
		try {
			const data = await api<ProviderTemplatesResponse>('/templates');
			freeEnabled = data.free_enabled;
			templates = data.items ?? [];
			modelsdev = data.modelsdev ?? null;
		} catch (error) {
			failed = error instanceof Error ? error.message : String(error);
		}
	}

	async function enableFree() {
		freeBusy = true;
		try {
			freeEnabled = true;
			await Promise.all([loadCatalog(), refreshProviders()]);
		} finally {
			freeBusy = false;
		}
	}

	async function toggleFree(enabled: boolean) {
		if (freeBusy) return;
		if (enabled) {
			freeEnabled = false;
			freeConsentOpen = true;
			return;
		}
		freeBusy = true;
		try {
			await api('/settings/connections', {
				method: 'PATCH',
				body: JSON.stringify({ free_enabled: false })
			});
			freeEnabled = false;
			await Promise.all([loadCatalog(), refreshProviders()]);
			toast.success($t('ui.settingsPage.freeConnectionsDisabledToast'));
		} catch (error) {
			toast.error(error instanceof Error ? error.message : String(error));
		} finally {
			freeBusy = false;
		}
	}

	$effect(() => {
		if (!addOpen) freeConsentOpen = false;
	});

	let readingCatalog: Promise<void> | null = null;

	function readCatalog(): Promise<void> {
		readingCatalog ??= loadCatalog().finally(() => {
			readingCatalog = null;
		});
		return readingCatalog;
	}

	async function loadAllModels(restart = false) {
		allLoading = true;
		allFailed = '';
		try {
			if (restart) {
				allModels = [];
				allTotal = 0;
			}
			const offset = allModels.length;
			const page = await api<{ items: Model[]; total: number }>(
				'/models?limit=' + allPageSize + '&offset=' + offset
			);
			allModels = [...allModels, ...(page.items ?? [])];
			allTotal = page.total ?? allModels.length;
		} catch (error) {
			allFailed = error instanceof Error ? error.message : String(error);
		} finally {
			allLoading = false;
		}
	}

	// The switch belongs to the connection, so one row action updates every row
	// the All models list already holds for that connection.
	async function setAllowOverrides(providerId: string, allowed: boolean) {
		try {
			const updated = await api<Provider>('/connections/' + encodeURIComponent(providerId), {
				method: 'PATCH',
				body: JSON.stringify({ allow_overrides: allowed })
			});
			onProviderChanged(updated);
			allModels = allModels.map((model) =>
				model.provider_id === providerId ? { ...model, allow_overrides: allowed } : model
			);
		} catch (error) {
			toast.error(
				$t('ui.pages.providersPage.override.failed', {
					values: { detail: error instanceof Error ? error.message : String(error) }
				})
			);
		}
	}

	let addPreset = $state('');

	async function openAdd(providerId = '') {
		addPreset = typeof providerId === 'string' ? providerId : '';
		await readCatalog();
		addOpen = true;
		writeURL();
	}

	async function updateCatalog() {
		updating = true;
		try {
			const result = await api<CatalogRefreshResult>('/catalog/refresh', { method: 'POST' });
			modelsdev = result.metadata?.modelsdev ?? modelsdev;
			const notice = $t('ui.pages.providersPage.header.catalogUpdated', {
				values: {
					updated: result.updated,
					skipped: result.skipped,
					failed: result.failed,
					matched: result.metadata?.models_matched ?? 0,
					changed: result.metadata?.prices_changed ?? 0
				}
			});
			const failures = (result.providers ?? [])
				.filter((outcome) => outcome.status === 'failed')
				.map((outcome) =>
					$t('ui.pages.providersPage.header.connectionFailed', {
						values: { label: outcome.label || outcome.provider_id, detail: outcome.detail ?? '' }
					})
				);
			await Promise.all([load(), loadCatalog(), loadQuota()]);
			if (failures.length > 0 || result.metadata_error) {
				toast.error(
					$t('ui.pages.providersPage.header.catalogPartial', {
						values: { failed: result.failed + (result.metadata_error ? 1 : 0) }
					})
				);
			} else {
				toast.success(notice);
			}
		} catch (error) {
			toast.error(
				$t('ui.pages.providersPage.header.catalogFailed', {
					values: { detail: error instanceof Error ? error.message : String(error) }
				})
			);
		} finally {
			updating = false;
		}
	}

	// An attention chip or the unpriced tag passes the one model filter it wants
	// the pane to start on; every other entry starts on every model.
	function selectProvider(id: string, label: ModelLabelFilter = 'all') {
		modelLabel = label;
		selectedId = id;
		view = 'provider';
		paneOpen = true;
		writeURL();
	}

	function selectAllModels() {
		view = 'models';
		tab = 'models';
		paneOpen = true;
		writeURL();
		void loadAllModels(true);
	}

	function backToList() {
		paneOpen = false;
		writeURL();
	}

	function selectTab(next: string) {
		tab = next;
		writeURL();
	}

	async function refreshDev() {
		await loadCatalog();
	}

	function onProviderChanged(updated: Provider) {
		providers = providers.map((provider) => (provider.id === updated.id ? updated : provider));
	}

	async function onAdded(providerId: string) {
		await Promise.all([refreshProviders(), loadQuota()]);
		const added = providers.find((provider) => provider.id === providerId);
		if (added) {
			selectProvider(providerId);
		} else {
			writeURL();
		}
		toast.success(
			$t('ui.pages.providersPage.review.added', {
				values: { label: added?.label ?? providerId, count: added?.counts.models ?? 0 }
			})
		);
	}

	function onDeleted() {
		selectedId = '';
		tab = 'models';
		void loadQuota();
		paneOpen = false;
		void load().then(() => {
			requestAnimationFrame(() => {
				const target =
					document.querySelector<HTMLElement>('[aria-current="true"]') ??
					document.getElementById('add-connection-button');
				target?.focus();
			});
		});
	}

	const formatsFor = (provider: Provider) =>
		(provider.available_formats ?? []).length > 0
			? (provider.available_formats ?? [])
			: API_FORMATS.map((format) => ({
					format,
					default_base_url: provider.base_url,
					key_header: provider.key_header,
					models_format: provider.models_format,
					label: format
				}));
</script>

<svelte:head><title>{$t('ui.pages.providersPage.header.title')} · Relo</title></svelte:head>

<div class="flex min-h-full flex-col">
	<PageHeader
		title="ui.pages.providersPage.header.title"
		description="ui.pages.providersPage.header.subtitle"
	>
		{#snippet titleSuffix()}
			{#if view === 'models' && paneOpen}
				<span
					class="shrink-0 rounded-full bg-sunken px-2 py-0.5 font-mono text-xs text-muted-foreground max-sm:hidden"
				>
					{$t('ui.pages.providersPage.list.modelCount', { values: { count: allTotal } })}
				</span>
			{/if}
		{/snippet}
		{#snippet actions()}
			<Button
				id="add-connection-button"
				onclick={() => void openAdd(view === 'provider' && paneOpen && selected ? selected.id : '')}
			>
				<Icon name="plus" size={14} />
				{$t('ui.pages.providersPage.header.addProvider')}
			</Button>
		{/snippet}
	</PageHeader>

	<div class="page-frame page-stack pt-2">
		{#if failed}
			<p class="text-sm text-destructive" role="alert">
				{$t('ui.pages.providersPage.list.loadFailed', { values: { detail: failed } })}
			</p>
		{/if}

		{#if loading && providers.length === 0}
			<div class="flex flex-col gap-3">
				{#each [0, 1, 2, 3] as row (row)}
					<div class="h-16 animate-pulse rounded-xl bg-muted/40 shadow-float-1"></div>
				{/each}
			</div>
		{:else if providers.length === 0 && view === 'provider'}
			<div
				class="empty-panel rounded-card border-[1.5px] border-dashed border-accent-border bg-accent-soft"
			>
				<h2 class="section-heading text-ink">{$t('ui.pages.providersPage.list.emptyTitle')}</h2>
				<p class="max-w-[46ch] text-sm text-muted-foreground">
					{$t('ui.pages.providersPage.list.emptyBody')}
				</p>
				<Button onclick={() => void openAdd()}>
					<Icon name="plus" size={14} />
					{$t('ui.pages.providersPage.header.addProvider')}
				</Button>
			</div>
		{:else}
			<div class="flex">
				<main class="min-w-0 flex-1">
					{#if !paneOpen}
						<ConnectionsOverview
							{cards}
							{updating}
							onopen={selectProvider}
							onrefresh={() => {
								void refreshProviders();
								void loadQuota();
							}}
							onallmodels={selectAllModels}
							onupdate={() => void updateCatalog()}
							onadd={() => void openAdd()}
						/>
					{:else if view === 'models'}
						<div class="flex flex-col">
							<ModelList
								models={allModels}
								loading={allLoading}
								failed={allFailed}
								showProvider
								{providerLabels}
								filters={allFilters}
								onfilters={(next) => (allFilters = next)}
								hasMore={allModels.length < allTotal}
								onloadmore={() => void loadAllModels(false)}
								onreload={() => void loadAllModels(true)}
								onopenprovider={(id) => selectProvider(id)}
								onallowoverrides={(providerId, allowed) =>
									void setAllowOverrides(providerId, allowed)}
							>
								{#snippet toolbarStart()}
									<Button variant="outline" onclick={backToList}>
										<Icon name="arrow-left" size={14} />
										{$t('ui.pages.providersPage.pane.back')}
									</Button>
								{/snippet}
								{#snippet toolbarTitle()}
									<div class="flex min-w-0 items-center justify-center gap-2 sm:hidden">
										<span
											class="shrink-0 rounded-full bg-sunken px-2 py-0.5 font-mono text-xs text-muted-foreground"
										>
											{$t('ui.pages.providersPage.list.modelCount', {
												values: { count: allTotal }
											})}
										</span>
									</div>
								{/snippet}
							</ModelList>
						</div>
					{:else if selected}
						{#key selected.id}
							<ProviderPane
								provider={selected}
								formats={formatsFor(selected)}
								windows={quotaByConnection.get(selected.id) ?? []}
								{quotaLoading}
								{quotaFailed}
								labelFilter={modelLabel}
								{tab}
								ontab={selectTab}
								onback={backToList}
								onchanged={onProviderChanged}
								ondeleted={onDeleted}
								onquotas={() => {
									void loadQuota();
									void loadCatalog();
								}}
								onaddaccount={() => void openAdd(selected.id)}
							/>
						{/key}
					{:else}
						<div class="flex items-center justify-center py-6 text-sm text-muted-foreground">
							{$t('ui.pages.providersPage.pane.notFound')}
						</div>
					{/if}
				</main>
			</div>
		{/if}
	</div>
</div>

<AddProviderStepper
	{freeEnabled}
	{freeBusy}
	onfreetoggle={(enabled) => void toggleFree(enabled)}
	bind:open={addOpen}
	presetProviderId={addPreset}
	{templates}
	{modelsdev}
	{providers}
	onadded={onAdded}
	ondiscarded={closeAddFlow}
	onrefreshdev={refreshDev}
/>

<FreeConsentDialog layer="above" bind:open={freeConsentOpen} onenabled={() => void enableFree()} />

<ScrollToTop />
