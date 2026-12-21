<script lang="ts">
	import { onMount } from 'svelte';
	import type { Snippet } from 'svelte';
	import { fade } from 'svelte/transition';
	import { t } from 'svelte-i18n';

	import Button from '$lib/components/ui/button.svelte';
	import Icon from '$lib/components/ui/icon.svelte';
	import IconAction from '$lib/components/ui/icon-action.svelte';
	import RailLabel from './rail-label.svelte';
	import RouteTunnel from './route-tunnel.svelte';
	import RoutingUniverseList from './routing-universe-list.svelte';
	import { reducedMotion } from '$lib/card-layout-motion';
	import { ageOf } from '$lib/format';
	import {
		MIN_TUNNEL_WIDTH,
		RAIL_LIMIT,
		routeTunnel,
		tunnelHeight,
		type TunnelTraffic
	} from '$lib/route-tunnel';
	import type { AccessKey, Provider } from '$lib/types';
	import { cn } from '$lib/utils';

	interface Props {
		traffic: TunnelTraffic;
		keys: AccessKey[];
		providers: Provider[];
		live?: boolean;
		loading?: boolean;
		pending?: Snippet;
		/** When the window's rollups were last read. */
		refreshedAt: number;
		/** Reads the window again, in the window the page shows. */
		onrefresh: () => Promise<void>;
		onadd: () => void;
		class?: string;
	}

	let {
		traffic,
		keys,
		providers,
		live = false,
		loading = false,
		pending,
		refreshedAt,
		onrefresh,
		onadd,
		class: className
	}: Props = $props();

	const FRESH_TICK_MS = 30_000;
	let now = $state(Date.now());
	onMount(() => {
		const timer = setInterval(() => (now = Date.now()), FRESH_TICK_MS);
		return () => clearInterval(timer);
	});
	const age = $derived(ageOf(refreshedAt, now));

	let refreshing = $state(false);
	async function refresh() {
		if (refreshing) return;
		refreshing = true;
		try {
			await onrefresh();
		} finally {
			refreshing = false;
		}
	}

	let width = $state(0);
	let height = $state(0);

	const tunnel = $derived(
		routeTunnel(traffic, {
			keys,
			providers,
			console: $t('ui.pages.dashboard.universeConsole'),
			limit: RAIL_LIMIT
		})
	);

	const narrow = $derived(width > 0 && width < MIN_TUNNEL_WIDTH);
	const empty = $derived(tunnel.agents.length === 0 && tunnel.connections.length === 0);
	const FADE_MS = 160;
	const FADE_OUT_MS = 120;
</script>

<div class={cn('section-surface flex flex-col p-4 sm:p-5', className)}>
	<div class="mb-4 flex flex-wrap items-start justify-between gap-x-3 gap-y-2">
		<div class="min-w-0">
			<h2 class="section-heading flex items-center gap-2">
				<Icon name="route" size={15} class="shrink-0 text-faint" />
				{$t('ui.pages.dashboard.universeTitle')}
			</h2>
			<p class="text-xs text-muted-foreground">{$t('ui.pages.dashboard.universeDesc')}</p>
		</div>
		<div class="ml-auto flex shrink-0 items-center gap-2">
			{#if !loading && tunnel.total > 0}
				<span class="mono-data text-[0.8125rem] text-muted-foreground">
					{$t('ui.pages.dashboard.universeTotal', { values: { count: tunnel.total } })}
				</span>
			{/if}
			{#if refreshedAt > 0}
				<span class="text-xs text-muted-foreground">
					{$t('ui.pages.dashboard.universeRefreshed', { values: { age } })}
				</span>
			{/if}
			<IconAction
				icon="refresh"
				label={$t('ui.pages.dashboard.universeRefresh')}
				onclick={() => void refresh()}
				disabled={refreshing}
				spin={refreshing}
			/>
		</div>
	</div>
	<div bind:clientWidth={width} class="flex min-w-0 flex-1 flex-col">
		{#if loading}
			{@render pending?.()}
		{:else if providers.length === 0}
			<div
				class="flex w-full flex-1 flex-col items-center justify-center gap-3 rounded-panel border-[1.5px] border-dashed border-accent-border bg-accent-soft px-4 py-10 text-center"
			>
				<p class="max-w-xs text-sm text-muted-foreground">
					{$t('ui.pages.dashboard.universeEmpty')}
				</p>
				<Button size="sm" onclick={onadd}>
					<Icon name="plus" size={14} />
					{$t('ui.pages.providersPage.header.addProvider')}
				</Button>
			</div>
		{:else if narrow}
			<div class="relative flex min-w-0 flex-1 flex-col">
				{#if empty}
					<p
						class="flex flex-1 items-center justify-center py-8 text-center text-sm text-muted-foreground"
						in:fade={{ duration: reducedMotion() ? 0 : FADE_MS }}
						out:fade={{ duration: reducedMotion() ? 0 : FADE_OUT_MS }}
					>
						{$t('ui.pages.dashboard.universeNoTraffic')}
					</p>
				{:else}
					<RoutingUniverseList {tunnel} />
				{/if}
			</div>
		{:else}
			<div class="mb-2 flex items-center justify-between gap-3">
				<RailLabel icon="device-desktop" label={$t('ui.pages.dashboard.universeClients')} />
				<RailLabel icon="plug-connected" label={$t('ui.pages.dashboard.universeProviders')} />
			</div>
			<div
				bind:clientHeight={height}
				class="canvas relative min-w-0 flex-1"
				style="min-height: {tunnelHeight(tunnel)}px"
			>
				{#if empty}
					<p
						class="absolute inset-0 flex items-center justify-center px-4 text-center text-sm text-muted-foreground"
						in:fade={{ duration: reducedMotion() ? 0 : FADE_MS }}
						out:fade={{ duration: reducedMotion() ? 0 : FADE_OUT_MS }}
					>
						{$t('ui.pages.dashboard.universeNoTraffic')}
					</p>
				{:else if width > 0}
					<RouteTunnel {tunnel} {width} {height} {live} />
				{/if}
			</div>
			<p class="mt-2.5 text-xs text-muted-foreground">
				{$t('ui.pages.dashboard.universeLegend')}
			</p>
		{/if}
	</div>
</div>

<style>
	.canvas {
		background-color: var(--sunken);
		background-image: radial-gradient(var(--line) 1px, transparent 1px);
		background-size: 20px 20px;
		border-radius: var(--radius-panel);
		overflow: hidden;
		transition: min-height 400ms cubic-bezier(0.2, 0.8, 0.2, 1);
	}

	@media (prefers-reduced-motion: reduce) {
		.canvas {
			transition: none;
		}
	}
</style>
