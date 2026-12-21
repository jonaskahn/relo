<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from 'svelte-i18n';
	import { flip } from 'svelte/animate';
	import { cubicOut } from 'svelte/easing';
	import { fade, fly } from 'svelte/transition';

	import { page } from '$app/state';

	import CallbackEnjoy from '$lib/components/providers/callback-enjoy.svelte';
	import Icon from '$lib/components/ui/icon.svelte';
	import LogoMark from '$lib/components/ui/logo-mark.svelte';
	import ProviderLogo from '$lib/components/ui/provider-logo.svelte';
	import StatusBadge from '$lib/components/ui/status-badge.svelte';
	import { pageMotion } from '$lib/page-motion';
	import { prefersReducedMotion } from '$lib/tab-motion';
	import type { CallbackStatus } from '$lib/types';
	import {
		readMs,
		expiredState,
		initialState,
		isFinal,
		pollCallback,
		statusPath,
		windMs,
		type CallbackState
	} from './login.svelte';

	const provider = $derived(page.params.provider ?? '');
	const ticket = $derived(page.url.searchParams.get('ticket') ?? '');

	let login = $state<CallbackState>(initialState());
	// The page's own arc, in order: it reports the login while that runs, then
	// the result arrives, then the page comes apart around it. Separate states
	// rather than one flag because each has to be true on its own — the wind is
	// a class on the same <main> the result is drawn in, so the two cannot
	// share a boolean.
	type Leave = 'working' | 'result' | 'dissolve';
	let leave = $state<Leave>('working');
	let reduced = $state(false);

	const durations = $derived({
		step: reduced ? 0 : 180,
		fade: reduced ? 0 : 180,
		swap: reduced ? 0 : 160
	});

	/** The three steps a login walks, and how far this one has got them. */
	const steps = $derived(
		[
			{ key: 'authorized', label: $t('ui.callback.stepAuthorized', { values: { provider } }) },
			{ key: 'exchanging', label: $t('ui.callback.stepExchanging') },
			{ key: 'stored', label: $t('ui.callback.stepStored') }
		].map((step, index) => ({ ...step, state: stepState(index) }))
	);

	const showSteps = $derived(login.phase !== 'expired');

	function stepState(index: number): 'done' | 'active' | 'failed' | 'pending' {
		if (login.phase === 'connected') return 'done';
		if (index === 0) return 'done';
		if (login.phase === 'expired') return 'pending';
		if (index === 1) return login.phase === 'failed' ? 'failed' : 'active';
		return 'pending';
	}

	/** The steps that reached an outcome draw the rail behind them in the
	 *  outcome's own colour, so the rail reports progress without a number. */
	const railTone = $derived(
		login.phase === 'connected'
			? 'bg-ok'
			: login.phase === 'failed'
				? 'bg-danger'
				: login.phase === 'working'
					? 'bg-accent'
					: 'bg-line'
	);

	const heading = $derived(
		login.phase === 'connected'
			? $t('ui.callback.connectedTitle')
			: login.phase === 'failed'
				? $t('ui.callback.failedTitle')
				: login.phase === 'expired'
					? $t('ui.callback.expiredTitle')
					: $t('ui.callback.heading')
	);

	const summary = $derived(
		login.phase === 'connected'
			? $t('ui.callback.connectedBody')
			: login.phase === 'failed'
				? $t('ui.callback.failure.' + failureKey())
				: login.phase === 'expired'
					? $t('ui.callback.expiredBody')
					: $t('ui.callback.summary')
	);

	/** The refusal the daemon named, mapped to the copy that explains it. A
	 *  refusal Relo does not name reads as the exchange itself having failed. */
	function failureKey(): string {
		switch (login.error) {
			case 'denied':
				return 'denied';
			case 'state':
				return 'state';
			case 'timeout':
				return 'timeout';
			default:
				return 'exchange';
		}
	}

	const badge = $derived(
		login.phase === 'connected'
			? { kind: 'pass' as const, label: $t('ui.callback.markerConnected') }
			: login.phase === 'working'
				? { kind: 'muted' as const, label: $t('ui.callback.markerWorking') }
				: { kind: 'fail' as const, label: $t('ui.callback.markerFailed') }
	);

	/** Closes the window the sign-in opened, and does nothing else. A tab the
	 *  operator navigated to by hand is not one a script may close, and the
	 *  browser refuses the call quietly rather than failing, so the page has
	 *  simply finished there. */
	function closeTab() {
		window.opener = null;
		window.close();
	}

	/** Arms the page's leave. The result arrives as soon as the login settles —
	 *  there is no wait before it, because the result is the only thing this tab
	 *  has left to say. It then sits still long enough to be read, and only then
	 *  does the page come apart.
	 *
	 *  The waits are their own timers rather than part of the poll's schedule, so
	 *  a slow poll cannot stretch them. */
	function beginLeave(): void {
		const read = reduced ? 0 : readMs;
		const wind = reduced ? 0 : windMs;
		leave = 'result';
		setTimeout(() => {
			leave = 'dissolve';
			setTimeout(closeTab, wind);
		}, read);
	}

	onMount(() => {
		reduced = prefersReducedMotion();

		if (!ticket) {
			settle(expiredState());
			return;
		}
		pollCallback({
			ticket,
			fetchStatus: readStatus,
			onChange: settle,
			schedule: (run, ms) => setTimeout(run, ms)
		});
	});

	/** Records a login's outcome. A login that has one begins the page's leave;
	 *  one still running stays put. */
	function settle(next: CallbackState): void {
		login = next;
		if (isFinal(next)) beginLeave();
	}

	async function readStatus(current: string): Promise<CallbackStatus | null> {
		const response = await fetch(statusPath(provider, current), {
			headers: { Accept: 'application/json' },
			cache: 'no-store'
		});
		if (response.status === 404) return null;
		if (!response.ok) throw new Error(String(response.status));
		return (await response.json()) as CallbackStatus;
	}
</script>

<svelte:head><title>{$t('ui.callback.documentTitle')}</title></svelte:head>

<div aria-hidden="true" class="callback-bed"></div>

{#if leave === 'working'}
	<main class="flex min-h-dvh items-center justify-center bg-canvas px-4 py-8">
		<div in:pageMotion class="w-full max-w-md rounded-card bg-surface shadow-float-1 p-6 shadow-1">
			<div class="flex items-center gap-2.5">
				<LogoMark class="size-6 text-accent-strong" />
				<ProviderLogo id={provider} label={provider} size="xs" />
				<span class="truncate text-xs font-medium text-muted-foreground" title={provider}>
					{provider}
				</span>
			</div>

			<h1 class="mt-4 text-base font-semibold text-ink">{heading}</h1>
			<p class="mt-2 max-w-[72ch] text-sm leading-relaxed text-muted-foreground">{summary}</p>

			<div class="mt-4" in:fade={{ duration: durations.swap }} out:fade={{ duration: 80 }}>
				<StatusBadge kind={badge.kind} label={badge.label} />
			</div>

			{#if showSteps}
				<ol class="mt-6 flex flex-col gap-0" aria-label={$t('ui.callback.stepsLabel')}>
					{#each steps as step, index (step.key)}
						{@const settled = step.state === 'done' || step.state === 'failed'}
						<li
							class="relative flex items-center gap-3 pb-4 last:pb-0"
							in:fly={{ y: 6, duration: durations.step, easing: cubicOut }}
							animate:flip={{ duration: durations.step }}
						>
							{#if index < steps.length - 1}
								<span
									aria-hidden="true"
									class="absolute top-6 left-[11px] h-[calc(100%-1.25rem)] w-px transition-colors duration-200 {railTone}"
								></span>
							{/if}
							<span
								class="relative z-10 flex size-6 shrink-0 items-center justify-center rounded-full bg-surface {settled
									? step.state === 'failed'
										? 'text-danger'
										: 'text-ok'
									: step.state === 'active'
										? 'text-accent-strong'
										: 'text-muted-foreground'}"
							>
								{#if step.state === 'done'}
									<Icon name="check" size={14} />
								{:else if step.state === 'failed'}
									<Icon name="circle-x" size={14} />
								{:else if step.state === 'active'}
									<Icon name="loader" size={14} spin />
								{:else}
									<Icon name="clock" size={14} />
								{/if}
							</span>
							<span
								class="text-sm {step.state === 'pending'
									? 'text-muted-foreground'
									: step.state === 'failed'
										? 'text-danger'
										: 'text-ink'}"
							>
								{step.label}
							</span>
						</li>
					{/each}
				</ol>
			{/if}

			{#if login.account}
				<p class="mt-5 text-sm text-muted-foreground">
					{$t('ui.callback.accountLabel')}:
					<span class="mono-data ml-1 text-xs text-ink">{login.account}</span>
				</p>
			{/if}

			<div class="mt-6 flex min-w-0 flex-col gap-0.5">
				<span class="text-xs text-muted-foreground">{$t('ui.callback.closeHint')}</span>
			</div>
		</div>
	</main>
{:else}
	<main
		class="flex min-h-dvh items-center justify-center bg-canvas px-4 py-8"
		class:callback-wind={leave === 'dissolve'}
		style:--wind-ms={`${windMs}ms`}
	>
		<CallbackEnjoy ok={login.phase === 'connected'} account={login.account} />
	</main>
{/if}

<style>
	.callback-bed {
		position: fixed;
		inset: 0;
		z-index: -1;
		background: color-mix(in srgb, var(--ink) 6%, var(--canvas));
	}

	.callback-wind {
		--wind-px: 3px;
		--wind-edge: 8%;
	}

	@keyframes callback-wind {
		from {
			mask-position: 0 100%;
		}
		to {
			mask-position: 0 0;
		}
	}

	@media (prefers-reduced-motion: no-preference) {
		.callback-wind {
			-webkit-mask-image:
				linear-gradient(to top right, transparent 0, white var(--wind-edge)),
				repeating-conic-gradient(
					white 0% 25%,
					transparent 25% 50%,
					white 50% 75%,
					transparent 75% 100%
				);
			-webkit-mask-size:
				100% 100%,
				var(--wind-px) var(--wind-px);
			-webkit-mask-repeat: no-repeat, repeat;
			-webkit-mask-composite: source-in;
			mask-image:
				linear-gradient(to top right, transparent 0, white var(--wind-edge)),
				repeating-conic-gradient(
					white 0% 25%,
					transparent 25% 50%,
					white 50% 75%,
					transparent 75% 100%
				);
			mask-size:
				100% 100%,
				var(--wind-px) var(--wind-px);
			mask-repeat: no-repeat, repeat;
			mask-composite: intersect;
			animation: callback-wind var(--wind-ms) steps(100, end) forwards;
		}
	}
</style>
