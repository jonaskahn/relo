<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { t } from 'svelte-i18n';
	import { goto } from '$app/navigation';
	import { api } from '$lib/api';
	import { coalesceReload } from '$lib/refresh';
	import { subscribe } from '$lib/sse';
	import PageHeader from '$lib/components/ui/page-header.svelte';
	import RoutingUniverse from '$lib/components/dashboard/routing-universe.svelte';
	import ActivityCalendar from '$lib/components/dashboard/activity-calendar.svelte';
	import ActivityHighlights from '$lib/components/dashboard/activity-highlights.svelte';
	import AttentionBand from '$lib/components/dashboard/attention-band.svelte';
	import DoctorChecks from '$lib/components/dashboard/doctor-checks.svelte';
	import RecentRequests from '$lib/components/dashboard/recent-requests.svelte';
	import HealthBoard from '$lib/components/dashboard/health-board.svelte';
	import SpendBlock from '$lib/components/dashboard/spend-block.svelte';
	import TrendChart from '$lib/components/dashboard/trend-chart.svelte';
	import TokenMixDonut from '$lib/components/dashboard/token-mix-donut.svelte';
	import KpiTile from '$lib/components/dashboard/kpi-tile.svelte';
	import AnimatedNumber from '$lib/components/ui/animated-number.svelte';
	import Segmented from '$lib/components/ui/segmented.svelte';
	import Button from '$lib/components/ui/button.svelte';
	import Icon, { type IconName } from '$lib/components/ui/icon.svelte';
	import { formatCost, formatTokens, formatTokensExact, formatUptime } from '$lib/format';
	import {
		accountAttention,
		activityStats,
		activityYearDays,
		activityYearStart,
		deltaPercent,
		healthCards,
		readDashboardLive,
		rowTokens,
		spendRows,
		spendSets,
		showsDayLabels,
		summaryWindow,
		windowStart,
		writeDashboardLive,
		isWindowPeriod,
		type WindowPeriod
	} from '$lib/dashboard';
	import { browserStorage } from '$lib/filter-panel';
	import { mergeRollups, providerReadChunks } from '$lib/usage-filters';
	import type { TunnelTraffic } from '$lib/route-tunnel';
	import { bucketDays, heatmapCells, type ChartMetric } from '$lib/usage-charts';
	import type {
		AccessKey,
		Account,
		DoctorCheck,
		Provider,
		QuotaWindow,
		StatusResponse,
		UsageLogRow,
		UsageRollupRow
	} from '$lib/types';

	let status = $state.raw<StatusResponse | null>(null);
	let providers = $state.raw<Provider[]>([]);
	let doctor = $state.raw<DoctorCheck[]>([]);
	let doctorLoading = $state(true);
	let doctorFailed = $state('');
	let accounts = $state.raw<Account[]>([]);
	let quotaWindows = $state.raw<QuotaWindow[]>([]);
	let accountsLoading = $state(true);
	let contentLoading = $state(true);
	let healthFailed = $state('');
	let summaryRows = $state.raw<UsageRollupRow[]>([]);
	let previousRows = $state.raw<UsageRollupRow[]>([]);
	let clientRows = $state.raw<UsageRollupRow[]>([]);
	let keys = $state.raw<AccessKey[]>([]);
	let dailyAll = $state.raw<UsageRollupRow[]>([]);
	let activityDays = $state.raw<UsageRollupRow[]>([]);
	let activityDayKeys = $state<string[]>([]);
	let recent = $state.raw<UsageLogRow[]>([]);
	let activityFailed = $state('');
	let refreshedAt = $state(0);
	let live = $state(true);
	const RECENT_LIMIT = 19;
	const recentList = $derived(recent.slice(0, RECENT_LIMIT));

	let summaryPeriod = $state<WindowPeriod>('24h');

	const tunnelTraffic = $derived<TunnelTraffic>({
		clients: clientRows,
		connections: summaryRows,
		newest: recent[0] ?? null,
		since: windowStart(summaryPeriod, Date.now())
	});

	let trendMode = $state<ChartMetric>('requests');
	let dailyPaid = $state<UsageRollupRow[]>([]);

	const configuredProviders = $derived(providers.filter((provider) => provider.configured));
	const sets = $derived(spendSets(configuredProviders));
	const apiSpendRows = $derived(spendRows(sets.paid, summaryRows));
	const planUsageRows = $derived(spendRows(sets.plan, summaryRows));
	const freeUsageRows = $derived(spendRows(sets.free, summaryRows));

	const total = (rows: UsageRollupRow[], pick: (row: UsageRollupRow) => number) =>
		rows.reduce((sum, row) => sum + pick(row), 0);
	const sumRequests = (rows: UsageRollupRow[]) => total(rows, (row) => Number(row.Requests));
	const sumErrors = (rows: UsageRollupRow[]) => total(rows, (row) => Number(row.Errors));
	const sumCost = (rows: UsageRollupRow[]) => total(rows, (row) => Number(row.CostMicros));
	const sumTokens = (rows: UsageRollupRow[]) => total(rows, rowTokens);

	const requestsWindow = $derived(sumRequests(summaryRows));
	const errorsWindow = $derived(sumErrors(summaryRows));
	const paidIds = $derived(new Set(sets.paid.map((provider) => provider.id)));
	const paidSpendWindow = $derived(sumCost(summaryRows.filter((row) => paidIds.has(row.Key))));
	const tokensWindow = $derived(sumTokens(summaryRows));
	const tokensInWindow = $derived(total(summaryRows, (row) => Number(row.InputTokens)));
	const tokensOutWindow = $derived(total(summaryRows, (row) => Number(row.OutputTokens)));
	const durationSum = $derived(total(summaryRows, (row) => Number(row.DurationMs)));
	const avgDuration = $derived(requestsWindow > 0 ? durationSum / requestsWindow : 0);
	const successRate = $derived(
		requestsWindow > 0 ? ((requestsWindow - errorsWindow) / requestsWindow) * 100 : null
	);
	const requestsDelta = $derived(deltaPercent(requestsWindow, sumRequests(previousRows)));
	const tokensDelta = $derived(deltaPercent(tokensWindow, sumTokens(previousRows)));
	const healthBoard = $derived(healthCards(accounts, configuredProviders, quotaWindows));
	const healthLimited = $derived(
		healthBoard.filter((card) => card.health.state === 'limited').length
	);
	const healthNeedsSignin = $derived(
		healthBoard.filter((card) => card.health.state === 'needs_signin').length
	);
	const healthReady = $derived(
		healthBoard.filter((card) => ['ready', 'near', 'probing'].includes(card.health.state)).length
	);
	const attentionItems = $derived(accountAttention(accounts, quotaWindows));

	function accountWindows(accountId: string): QuotaWindow[] {
		return quotaWindows.filter((window) => window.credential_id === accountId);
	}

	const trendRows = $derived(trendMode === 'spend' ? dailyPaid : dailyAll);
	const trendDays = $derived(bucketDays(trendRows));
	const activityWeeks = $derived.by(() => {
		const byDay = new Map(activityDays.map((row) => [row.Key, Number(row.Requests)]));
		return heatmapCells(activityDayKeys.map((key) => ({ key, value: byDay.get(key) ?? 0 })));
	});
	const activityPoints = $derived.by(() => {
		const byDay = new Map(activityDays.map((row) => [row.Key, Number(row.Requests)]));
		return activityDayKeys.map((key) => ({ key, value: byDay.get(key) ?? 0 }));
	});
	const activityFigures = $derived(activityStats(activityPoints));
	const trendOptions: { value: ChartMetric; label: string; icon: IconName }[] = $derived([
		{ value: 'requests', label: $t('ui.pages.dashboard.trendRequests'), icon: 'list' },
		{ value: 'tokens', label: $t('ui.pages.dashboard.trendTokens'), icon: 'sparkles' },
		{ value: 'spend', label: $t('ui.pages.dashboard.trendSpend'), icon: 'currency-dollar' }
	]);
	// The trend's spend series reads the paid connections at day grain, so it
	// asks for the same days the window covers. A roster wider than the
	// daemon's filter cap is read in chunks rather than unfiltered, because an
	// unfiltered read would bring every plan's cost into API spend.
	function paidDaysUrls(chosen: readonly Provider[], start: number): string[] {
		return providerReadChunks(chosen.map((provider) => provider.id)).map((ids) => {
			let url = '/activity/usage?group_by=day&since_ms=' + start;
			for (const id of ids) url += '&provider=' + encodeURIComponent(id);
			return url;
		});
	}

	async function loadStatus() {
		try {
			const [s, p] = await Promise.all([
				api<StatusResponse>('/status'),
				api<{ items: Provider[] }>('/connections')
			]);
			status = s;
			providers = p.items ?? [];
		} catch (error) {
			activityFailed = error instanceof Error ? error.message : String(error);
		}
	}

	async function loadDoctor() {
		doctorLoading = true;
		doctorFailed = '';
		try {
			const report = await api<{ checks: DoctorCheck[] }>('/doctor');
			doctor = report.checks ?? [];
		} catch (error) {
			doctorFailed = error instanceof Error ? error.message : String(error);
		} finally {
			doctorLoading = false;
		}
	}

	async function loadHealth() {
		accountsLoading = true;
		healthFailed = '';
		try {
			const [accountList, windows] = await Promise.all([
				api<{ items: Account[] }>('/accounts'),
				api<{ items: QuotaWindow[] }>('/activity/quota')
			]);
			accounts = accountList.items ?? [];
			quotaWindows = windows.items ?? [];
		} catch (error) {
			healthFailed = error instanceof Error ? error.message : String(error);
		} finally {
			accountsLoading = false;
		}
	}

	async function loadTrendPaid() {
		try {
			const reads = await Promise.all(
				paidDaysUrls(sets.paid, windowStart(summaryPeriod, Date.now())).map((url) =>
					api<{ items: UsageRollupRow[] }>(url)
				)
			);
			dailyPaid = mergeRollups(reads.map((read) => read.items ?? []));
		} catch {
			dailyPaid = [];
		}
	}

	async function loadRecent() {
		try {
			const recentRows = await api<{ items: UsageLogRow[] }>(
				'/activity/requests?limit=' + RECENT_LIMIT
			);
			recent = recentRows.items ?? [];
		} catch (error) {
			activityFailed = error instanceof Error ? error.message : String(error);
		}
	}

	async function loadKeys() {
		try {
			keys = (await api<{ items: AccessKey[] }>('/clients/keys')).items ?? [];
		} catch {
			keys = [];
		}
	}

	// The equal window before the selected one is what a KPI delta compares
	// against, so switching the period re-asks only this read.
	async function loadSummary() {
		activityFailed = '';
		try {
			const window = summaryWindow(summaryPeriod, Date.now());
			const currentRead = api<{ items: UsageRollupRow[] }>(
				'/activity/usage?group_by=provider&since_ms=' + window.start
			);
			const clientRead = api<{ items: UsageRollupRow[] }>(
				'/activity/usage?group_by=client&since_ms=' + window.start
			);
			const previousRead =
				window.prevUntil > 0
					? api<{ items: UsageRollupRow[] }>(
							'/activity/usage?group_by=provider&since_ms=' +
								window.prevStart +
								'&until_ms=' +
								window.prevUntil
						)
					: null;
			const [current, clients, previous] = await Promise.all([
				currentRead,
				clientRead,
				previousRead
			]);
			summaryRows = current.items ?? [];
			clientRows = clients.items ?? [];
			previousRows = previous?.items ?? [];
			refreshedAt = Date.now();
		} catch (error) {
			activityFailed = error instanceof Error ? error.message : String(error);
		}
	}

	// The routing universe reads the window on its own: the same two rollups
	// the tiles read, so its rails and the figures beside it answer one
	// question. The window is the one the control selected, so a refresh
	// never asks for a different range than the page shows.
	async function loadTunnel() {
		activityFailed = '';
		try {
			const window = summaryWindow(summaryPeriod, Date.now());
			const [current, clients] = await Promise.all([
				api<{ items: UsageRollupRow[] }>(
					'/activity/usage?group_by=provider&since_ms=' + window.start
				),
				api<{ items: UsageRollupRow[] }>('/activity/usage?group_by=client&since_ms=' + window.start)
			]);
			summaryRows = current.items ?? [];
			clientRows = clients.items ?? [];
			refreshedAt = Date.now();
		} catch (error) {
			activityFailed = error instanceof Error ? error.message : String(error);
		}
	}

	// The trend follows the page window at day grain: it asks for the same
	// days the KPI strip covers, so the bars and the tiles agree.
	async function loadTrend() {
		try {
			dailyAll =
				(
					await api<{ items: UsageRollupRow[] }>(
						'/activity/usage?group_by=day&since_ms=' + windowStart(summaryPeriod, Date.now())
					)
				).items ?? [];
		} catch (error) {
			activityFailed = error instanceof Error ? error.message : String(error);
		}
	}

	async function loadActivity() {
		const now = Date.now();
		activityDayKeys = activityYearDays(now);
		try {
			activityDays =
				(
					await api<{ items: UsageRollupRow[] }>(
						'/activity/usage?group_by=day&since_ms=' + activityYearStart(now)
					)
				).items ?? [];
		} catch (error) {
			activityFailed = error instanceof Error ? error.message : String(error);
		}
	}

	async function loadEverything(includeRecent = live) {
		try {
			await Promise.all([
				loadStatus(),
				loadHealth(),
				loadKeys(),
				loadSummary(),
				loadTrend(),
				loadActivity(),
				loadTrendPaid(),
				includeRecent ? loadRecent() : Promise.resolve()
			]);
		} finally {
			contentLoading = false;
		}
	}

	function setLive(next: boolean) {
		live = next;
		writeDashboardLive(browserStorage(), next);
	}

	let refreshTimer: ReturnType<typeof setInterval>;
	let unsubLogs: (() => void) | undefined;
	let unsubQuota: (() => void) | undefined;
	const reloadRecent = coalesceReload(() => loadRecent());
	const reloadHealth = coalesceReload(() => loadHealth());
	let refreshing = false;

	onMount(() => {
		live = readDashboardLive(browserStorage());
		void loadEverything(true);
		void loadDoctor();
		refreshTimer = setInterval(() => {
			if (document.visibilityState !== 'visible' || refreshing) return;
			refreshing = true;
			void loadEverything().finally(() => (refreshing = false));
		}, 30_000);
		unsubLogs = subscribe('logs', () => {
			if (live) reloadRecent.schedule();
		});
		unsubQuota = subscribe('quota', () => reloadHealth.schedule());
	});
	onDestroy(() => {
		clearInterval(refreshTimer);
		unsubLogs?.();
		unsubQuota?.();
		reloadRecent.cancel();
		reloadHealth.cancel();
	});

	// The KPI tiles, the spend charts and both trend reads follow the page
	// window, while the doctor and the request tail keep their own scopes.
	function onSummaryPeriod(period: string) {
		if (isWindowPeriod(period)) summaryPeriod = period;
		void Promise.all([loadSummary(), loadTrend(), loadTrendPaid()]);
	}
</script>

<svelte:head><title>{$t('ui.pages.dashboard.title')} · Relo</title></svelte:head>

<PageHeader title="ui.pages.dashboard.title" description="ui.pages.dashboard.description">
	{#snippet actions()}
		<div class="min-w-0 max-w-full overflow-x-auto">
			<Segmented
				value={summaryPeriod}
				options={[
					{ value: '24h', label: $t('ui.common.window24h') },
					{ value: 'today', label: $t('ui.common.windowToday') },
					{ value: '7d', label: $t('ui.common.window7d') },
					{ value: '30d', label: $t('ui.common.window30d') },
					{ value: '60d', label: $t('ui.common.window60d') },
					{ value: '90d', label: $t('ui.common.window90d') },
					{ value: 'all', label: $t('ui.common.windowAll') }
				]}
				ariaLabel={$t('ui.pages.usagePage.rangeLabel')}
				onchange={onSummaryPeriod}
			/>
		</div>
	{/snippet}
</PageHeader>

{#snippet processing()}
	<div class="flex min-h-16 items-center justify-center py-4" role="status">
		<Icon name="loader" size={18} spin class="text-accent-strong" />
		<span class="sr-only">{$t('ui.common.loading')}</span>
	</div>
{/snippet}

<div class="page-frame page-stack pt-6">
	{#if activityFailed}
		<div
			class="flex items-center justify-between gap-3 rounded-card bg-danger/5 shadow-float-1 px-4 py-3 text-sm"
			role="alert"
		>
			<span class="flex min-w-0 items-center gap-2 text-danger">
				<Icon name="circle-alert" size={15} />
				<span class="min-w-0">{activityFailed}</span>
			</span>
			<Button variant="outline" size="sm" onclick={() => void loadEverything()}>
				<Icon name="refresh" size={14} />
				{$t('ui.common.retry')}
			</Button>
		</div>
	{/if}

	<AttentionBand
		items={attentionItems}
		onopen={(providerId) =>
			goto('/connections?provider=' + encodeURIComponent(providerId) + '&tab=accounts')}
	/>

	<div class="grid min-w-0 grid-cols-2 gap-[var(--grid-gap)] md:grid-cols-3 xl:grid-cols-6">
		<KpiTile
			icon="list"
			labelKey="ui.pages.dashboard.requests24h"
			loading={contentLoading}
			pending={processing}
			delta={requestsDelta}
		>
			<span class="font-mono text-[1.625rem] leading-none font-medium tabular-nums text-ink">
				<AnimatedNumber
					value={requestsWindow}
					format={(value) => Math.round(value).toLocaleString()}
				/>
			</span>
			<p class="min-h-4 text-xs text-muted-foreground">
				{#if errorsWindow > 0}{errorsWindow} {$t('ui.pages.dashboard.errors')}
				{:else if successRate !== null}{$t('ui.pages.dashboard.percentOk', {
						values: { value: successRate.toFixed(0) }
					})}
				{/if}
			</p>
		</KpiTile>

		<KpiTile
			icon="circle-check"
			labelKey="ui.pages.dashboard.successTile"
			loading={contentLoading}
			pending={processing}
		>
			<span class="font-mono text-[1.625rem] leading-none font-medium tabular-nums text-ink">
				<AnimatedNumber
					value={successRate ?? 0}
					format={(value) => (successRate === null ? '—' : value.toFixed(0) + '%')}
				/>
			</span>
			<p class="min-h-4 text-xs">
				{#if errorsWindow > 0}
					<span class="inline-flex items-center gap-1 text-danger">
						<Icon name="circle-alert" size={12} />{errorsWindow}
						{$t('ui.pages.dashboard.errors')}
					</span>
				{/if}
			</p>
		</KpiTile>

		<KpiTile
			icon="currency-dollar"
			labelKey="ui.pages.dashboard.paidSpend"
			loading={contentLoading}
			pending={processing}
		>
			<span class="font-mono text-[1.625rem] leading-none font-medium tabular-nums text-ink">
				<AnimatedNumber value={paidSpendWindow} format={(value) => formatCost(Math.round(value))} />
			</span>
			<p class="min-h-4 text-xs text-muted-foreground">
				{$t('ui.pages.dashboard.paidSpendHint', { values: { count: sets.paid.length } })}
			</p>
		</KpiTile>

		<KpiTile
			icon="sparkles"
			labelKey="ui.pages.dashboard.tokens"
			loading={contentLoading}
			pending={processing}
			delta={tokensDelta}
		>
			<span
				class="font-mono text-[1.625rem] leading-none font-medium tabular-nums text-ink"
				title={formatTokensExact(tokensWindow)}
				><AnimatedNumber
					value={tokensWindow}
					format={(value) => formatTokens(Math.round(value))}
				/></span
			>
			<p class="min-h-4 text-xs text-muted-foreground">
				{$t('ui.pages.usagePage.noteTokenMix', {
					values: {
						input: formatTokens(tokensInWindow),
						output: formatTokens(tokensOutWindow)
					}
				})}
			</p>
		</KpiTile>

		<KpiTile
			icon="clock"
			labelKey="ui.pages.dashboard.latency"
			loading={contentLoading}
			pending={processing}
		>
			<span class="font-mono text-[1.625rem] leading-none font-medium tabular-nums text-ink">
				<AnimatedNumber
					value={avgDuration}
					format={(value) => (value > 0 ? (value / 1000).toFixed(1) + 's' : '—')}
				/>
			</span>
			<p class="min-h-4 text-xs text-muted-foreground">
				{status ? formatUptime(status.uptime_seconds) : ''}
			</p>
		</KpiTile>

		<KpiTile
			icon="user"
			labelKey="ui.pages.dashboard.accountsKpi"
			loading={contentLoading}
			pending={processing}
		>
			<span class="font-mono text-[1.625rem] leading-none font-medium tabular-nums text-ink">
				<AnimatedNumber value={healthReady} format={(value) => String(Math.round(value))} /><span
					class="text-sm font-normal text-muted-foreground"
				>
					/ {accounts.length}</span
				>
			</span>
			<p class="min-h-4 text-xs">
				{#if healthLimited + healthNeedsSignin > 0}
					<span class="inline-flex items-center gap-1 text-warn">
						<Icon name="alert-triangle" size={12} />
						{healthLimited}
						{$t('ui.pages.dashboard.stateLimited')} · {healthNeedsSignin}
						{$t('ui.pages.dashboard.stateNeedsSignin')}
					</span>
				{/if}
			</p>
		</KpiTile>
	</div>

	<div class="grid min-w-0 grid-cols-1 gap-[var(--grid-gap)] max-sm:hidden md:grid-cols-12">
		<div class="min-w-0 md:col-span-10">
			<ActivityCalendar
				weeks={activityWeeks}
				loading={contentLoading}
				pending={processing}
				today={activityDayKeys[activityDayKeys.length - 1] ?? ''}
			/>
		</div>
		<div class="flex min-w-0 flex-col gap-[var(--grid-gap)] md:col-span-2">
			<div class="min-h-0 flex-1 [&>div]:h-full">
				<ActivityHighlights
					busiest={activityFigures.busiest}
					longest={activityFigures.longest}
					current={activityFigures.current}
					loading={contentLoading}
					pending={processing}
				/>
			</div>
		</div>
	</div>

	<div
		class="grid min-w-0 grid-cols-1 gap-[var(--grid-gap)] xl:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]"
	>
		<RoutingUniverse
			traffic={tunnelTraffic}
			{keys}
			providers={configuredProviders}
			{live}
			loading={contentLoading}
			pending={processing}
			{refreshedAt}
			onrefresh={loadTunnel}
			onadd={() => goto('/connections?add=1')}
			class="min-w-0 max-sm:hidden"
		/>

		<div class="flex min-w-0 flex-col gap-[var(--grid-gap)]">
			<TrendChart
				days={trendDays}
				metric={trendMode}
				options={trendOptions}
				showLabels={showsDayLabels(summaryPeriod)}
				loading={contentLoading}
				pending={processing}
				onmetric={(next) => (trendMode = next)}
			/>

			<TokenMixDonut rows={dailyAll} loading={contentLoading} pending={processing} />
		</div>
	</div>

	<HealthBoard
		cards={healthBoard}
		loading={contentLoading || (accountsLoading && accounts.length === 0)}
		failed={healthFailed}
		windowsOf={accountWindows}
		onretry={() => void loadHealth()}
		onadd={() => goto('/connections?add=1')}
		pending={processing}
	/>

	<div class="section-surface flex min-w-0 flex-col p-4 sm:p-5">
		<div class="mb-4">
			<h2 class="section-heading flex items-center gap-2">
				<Icon name="currency-dollar" size={15} class="shrink-0 text-faint" />
				{$t('ui.pages.dashboard.spendTitle')}
			</h2>
			<p class="text-xs text-muted-foreground">{$t('ui.pages.dashboard.spendTitleDesc')}</p>
		</div>
		<div class="grid min-w-0 grid-cols-1 gap-3 lg:grid-cols-3">
			<SpendBlock
				rows={apiSpendRows}
				titleKey="ui.pages.dashboard.spendApi"
				icon="key"
				descriptionKey="ui.pages.dashboard.spendApiDesc"
				emptyKey="ui.pages.dashboard.spendEmpty"
				loading={contentLoading}
				pending={processing}
			/>

			<SpendBlock
				rows={planUsageRows}
				titleKey="ui.pages.dashboard.spendPlan"
				icon="tag"
				descriptionKey="ui.pages.dashboard.spendPlanDesc"
				emptyKey="ui.pages.dashboard.spendPlanEmpty"
				loading={contentLoading}
				pending={processing}
			/>

			<SpendBlock
				rows={freeUsageRows}
				titleKey="ui.pages.dashboard.spendFree"
				icon="bolt"
				descriptionKey="ui.pages.dashboard.spendFreeDesc"
				emptyKey="ui.pages.dashboard.spendFreeEmpty"
				loading={contentLoading}
				pending={processing}
			/>
		</div>
	</div>

	<div
		class="grid min-w-0 grid-cols-1 gap-[var(--grid-gap)] lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]"
	>
		<RecentRequests
			rows={recentList}
			loading={contentLoading}
			{live}
			pending={processing}
			ontoggle={setLive}
			onviewall={() => goto('/logs')}
		/>

		<DoctorChecks
			checks={doctor}
			loading={doctorLoading}
			failed={doctorFailed}
			pending={processing}
			onretry={() => void loadDoctor()}
		/>
	</div>
</div>
