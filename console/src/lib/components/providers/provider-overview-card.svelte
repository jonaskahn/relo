<script lang="ts">
	import { t } from 'svelte-i18n';
	import { slide } from 'svelte/transition';
	import type { Account, Provider, QuotaWindow } from '$lib/types';
	import ProviderLogo from '$lib/components/ui/provider-logo.svelte';
	import Icon, { type IconName } from '$lib/components/ui/icon.svelte';
	import Card from '$lib/components/ui/card.svelte';
	import CardDescription from '$lib/components/ui/card-description.svelte';
	import CardTitle from '$lib/components/ui/card-title.svelte';
	import { connectionQuota, selectedAccount } from '$lib/provider-quota';
	import { isExperimentalConnection } from '$lib/provider-experimental';
	import { providerStatus, type ProviderStatusName } from '$lib/provider-status';
	import { ATTENTION_PERCENT } from '$lib/provider-attention';
	import { isCardOpenClick } from '$lib/card-target';
	import { cardLayoutCard, type CardLayout } from '$lib/theme.svelte';
	import BillingChip from './billing-chip.svelte';
	import FreeAvailableChip from './free-available-chip.svelte';
	import ProviderQuotaFooter from './provider-quota-footer.svelte';

	// The card leads with what the connection is and the account on show, and
	// closes with what the whole connection will do: the models it can route
	// and the rows that still have no price.
	interface Props {
		provider: Provider;
		accounts?: Account[];
		windows?: QuotaWindow[];
		layout?: CardLayout;
		onopen: (id: string) => void;
		onunpriced?: (id: string) => void;
		onreload?: () => void;
	}

	let {
		provider,
		accounts = [],
		windows = [],
		layout = 'vertical',
		onopen,
		onunpriced,
		onreload
	}: Props = $props();

	let picked = $state(0);
	let statusHovered = $state(false);
	const current = $derived(selectedAccount(accounts, picked));
	const status = $derived(providerStatus(provider));

	// The quota the accounts reported is the card's own reading. The pill
	// speaks for the connection: a connection with one account left to serve
	// is ready, and only a connection whose every account is spent says it
	// reached its limit. A spent account is marked on its own dot.
	const quota = $derived(connectionQuota(accounts, windows));
	// serving is the share the account with the most room left has used, which
	// is the reading that says how long the connection can keep serving.
	const serving = $derived(quota.atLimit ? 100 : quota.servingPercent);

	// Status is never carried by color alone: every state keeps its icon.
	const icons: Record<ProviderStatusName, IconName> = {
		ready: 'circle-check',
		paused: 'player-pause',
		needsSetup: 'alert-triangle',
		noAccount: 'user',
		signInAgain: 'lock',
		accountsPaused: 'player-pause',
		modelListFailed: 'circle-alert',
		noModelsOn: 'ban'
	};

	const pill = $derived.by((): { tone: string; icon: IconName; label: string } => {
		if (quota.atLimit) {
			return {
				tone: 'bg-danger/10 text-danger',
				icon: 'alert-triangle',
				label: $t('ui.pages.providersPage.status.limitReached')
			};
		}
		if (serving >= ATTENTION_PERCENT) {
			return {
				tone: 'bg-warn/10 text-warn',
				icon: 'alert-triangle',
				label: $t('ui.pages.providersPage.status.nearLimit')
			};
		}
		return {
			tone:
				status.tone === 'pass'
					? 'bg-ok/10 text-ok'
					: status.tone === 'warn'
						? 'bg-warn/10 text-warn'
						: 'bg-muted text-muted-foreground',
			icon: icons[status.name],
			label: $t(status.labelKey)
		};
	});

	const modelsOn = $derived(
		$t('ui.pages.providersPage.list.modelsOn', {
			values: { on: provider.counts.enabled_models, total: provider.counts.models }
		})
	);
	const modelsPercent = $derived(
		provider.counts.models === 0
			? 0
			: Math.round((provider.counts.enabled_models / provider.counts.models) * 100)
	);
	const atLimit = $derived(quota.atLimit);
	const pillName = $derived(
		quota.atLimit ? 'limitReached' : serving >= ATTENTION_PERCENT ? 'nearLimit' : status.name
	);
	// The lane logs what it is sent, so the card says so beside what it costs.
	const experimental = $derived(isExperimentalConnection(provider.template_id || provider.id));
</script>

<Card
	class="section-surface {cardLayoutCard(layout)} gap-0 py-5 transition-colors card-press {atLimit
		? 'card-limit'
		: ''}"
	onclick={(event) => {
		if (isCardOpenClick(event)) onopen(provider.id);
	}}
>
	<div class="flex min-h-0 min-w-0 flex-1 flex-col gap-4">
		<div class="flex items-start gap-3 px-5">
			<span class={provider.enabled ? '' : 'opacity-60'}>
				<ProviderLogo id={provider.template_id || provider.id} label={provider.label} />
			</span>
			<button
				type="button"
				data-provider-card={provider.id}
				data-plain
				class="min-w-0 flex-1 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
				aria-label={$t('ui.common.openCard', { values: { name: provider.label } })}
				onclick={() => onopen(provider.id)}
			>
				<CardTitle class="flex min-w-0 items-center gap-1.5 text-[0.9375rem]">
					<span class="min-w-0 truncate">{provider.label}</span>
					<BillingChip {provider} hover />
					<FreeAvailableChip {provider} />
					{#if experimental}
						<span
							data-experimental-chip
							class="badge shrink-0 bg-warn/10 text-ink ring-1 ring-warn/35"
						>
							{$t('ui.pages.providersPage.list.tagExperimental')}
						</span>
					{/if}
				</CardTitle>
				<CardDescription class="mt-1 truncate font-mono text-xs">{provider.id}</CardDescription>
			</button>
			<span
				data-status-pill={pillName}
				class="group inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium {pill.tone}"
				aria-label={pill.label}
				role="img"
				onmouseenter={() => (statusHovered = true)}
				onmouseleave={() => (statusHovered = false)}
			>
				<Icon name={pill.icon} size={12} />
				{#if statusHovered}
					<span transition:slide={{ duration: 150, axis: 'x' }} class="ms-1 whitespace-nowrap"
						>{pill.label}</span
					>
				{/if}
			</span>
		</div>
		<!-- The account line stays when a provider has none, so every header
		     in the row is the same height. -->
		<span
			data-account-line
			data-selected-account={current?.label}
			class="flex h-5 min-w-0 items-center gap-1.5 px-5 text-sm font-medium"
		>
			<Icon name="user" size={13} class="shrink-0 text-faint" />
			<span class="truncate">{current?.label || '\u00a0'}</span>
		</span>
		<ProviderQuotaFooter
			{provider}
			{accounts}
			{windows}
			{layout}
			needsCredentials={provider.auth !== 'none'}
			{picked}
			onpick={(next) => (picked = next)}
			{onreload}
		/>
		<div class="mt-auto flex min-w-0 items-center gap-2 px-5 text-xs">
			<span
				class="h-1.5 w-14 shrink-0 overflow-hidden rounded-full bg-accent-line"
				aria-hidden="true"
			>
				<span class="block h-full rounded-full bg-primary" style="width: {modelsPercent}%"></span>
			</span>
			<span class="min-w-0 truncate text-muted-foreground">{modelsOn}</span>
			{#if provider.counts.unpriced_models > 0}
				<button
					type="button"
					data-plain
					class="badge ms-auto shrink-0 bg-warn/10 text-warn hover:bg-warn/10"
					onclick={() => onunpriced?.(provider.id)}
				>
					<Icon name="tag" size={11} />
					{$t('ui.pages.providersPage.list.unpriced', {
						values: { count: provider.counts.unpriced_models }
					})}
				</button>
			{/if}
		</div>
	</div>
</Card>
