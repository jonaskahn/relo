<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from 'svelte-i18n';

	import { api, ApiError } from '$lib/api';
	import { DESKTOP_PICKER_PATH } from '$lib/integration-actions';
	import DesktopCoworkSection from '$lib/components/agents/desktop-cowork-section.svelte';
	import DesktopPickerTrustHelp from '$lib/components/agents/desktop-picker-trust-help.svelte';
	import Button from '$lib/components/ui/button.svelte';
	import Icon from '$lib/components/ui/icon.svelte';
	import type { DesktopPicker } from '$lib/types';

	// Claude Desktop's own model picker. It is off by default and the one control
	// that asks the operating system to trust a certificate, so turning it on shows
	// the risk first and writes nothing until the operator confirms.
	let picker = $state<DesktopPicker | null>(null);
	let busy = $state(false);
	let failure = $state('');
	let confirming = $state(false);
	// A certificate install that failed. The read that follows a refusal reports the
	// picker standing where it was, so this is what keeps the steps to install it by
	// hand on screen until one of them is seen to work.
	let installFailed = $state(false);
	let checking = $state(false);

	const path = DESKTOP_PICKER_PATH;
	// The refusals a certificate install leaves behind: declined by the operator, or
	// asked for and not yet seen. Nothing else offers the steps by hand.
	const INSTALL_FAILURES = new Set(['trust_declined', 'trust_pending']);
	const installing = $derived(installFailed || INSTALL_FAILURES.has(picker?.reason ?? ''));

	onMount(() => {
		void load();
	});

	async function load() {
		try {
			picker = (await api(path)) as DesktopPicker;
			// Only a trust the OS holds ends the recovery: the picker itself may still
			// be off, with the certificate already installed.
			if (picker.trust === 'trusted') installFailed = false;
		} catch (error) {
			failure = error instanceof Error ? error.message : String(error);
		}
	}

	async function run(request: () => Promise<unknown>, installing = false) {
		busy = true;
		failure = '';
		try {
			picker = (await request()) as DesktopPicker;
			confirming = false;
			installFailed = false;
		} catch (error) {
			failure = error instanceof Error ? error.message : String(error);
			if (installing && error instanceof ApiError && INSTALL_FAILURES.has(error.code)) {
				// The read that follows reports the picker where it was, so the reason the
				// install failed is kept here, and the retry control is left reachable.
				installFailed = true;
				confirming = false;
			}
			// A refusal carries a reason, and where the picker stands has moved.
			await load();
		} finally {
			busy = false;
		}
	}

	function turn(enabled: boolean) {
		void run(() => api(path, { method: 'PUT', body: JSON.stringify({ enabled }) }), enabled);
	}

	function removeTrust() {
		void run(() => api(`${path}/trust`, { method: 'DELETE' }));
	}

	// Reading again asks the OS where its trust stands and changes nothing: it is how a
	// certificate installed by hand is noticed. A failed read keeps the steps on screen.
	async function checkAgain() {
		checking = true;
		failure = '';
		await load();
		checking = false;
	}

	function reasonKey(reason: string): string {
		switch (reason) {
			case 'active':
				return 'ui.pages.integrationsPage.desktopPicker.reasonActive';
			case 'restart_required':
				return 'ui.pages.integrationsPage.desktopPicker.reasonRestart';
			case 'unsupported_platform':
				return 'ui.pages.integrationsPage.desktopPicker.reasonUnsupported';
			case 'not_installed':
				return 'ui.pages.integrationsPage.desktopPicker.reasonNotInstalled';
			case 'needs_desktop_proxy':
			case 'gateway_selected':
				return 'ui.pages.integrationsPage.desktopPicker.reasonNeedsProxy';
			case 'trust_pending':
				return 'ui.pages.integrationsPage.desktopPicker.reasonTrustPending';
			case 'trust_declined':
				return 'ui.pages.integrationsPage.desktopPicker.reasonTrustDeclined';
			case 'trust_remains':
				return 'ui.pages.integrationsPage.desktopPicker.reasonTrustRemains';
			case 'ca_unverified':
				return 'ui.pages.integrationsPage.desktopPicker.reasonCaUnverified';
			case 'off':
				return 'ui.pages.integrationsPage.desktopPicker.reasonOff';
			default:
				return 'ui.pages.integrationsPage.desktopPicker.reasonFailed';
		}
	}

	function trustKey(trust: string): string {
		switch (trust) {
			case 'trusted':
				return 'ui.pages.integrationsPage.desktopPicker.trustTrusted';
			case 'untrusted':
				return 'ui.pages.integrationsPage.desktopPicker.trustUntrusted';
			default:
				return 'ui.pages.integrationsPage.desktopPicker.trustUnknown';
		}
	}
</script>

<section class="space-y-3 border-t border-border pt-4">
	<div class="min-w-0">
		<h3 class="text-sm font-semibold">{$t('ui.pages.integrationsPage.desktopPicker.title')}</h3>
		<p class="text-xs text-muted-foreground">
			{$t('ui.pages.integrationsPage.desktopPicker.hint')}
		</p>
	</div>

	{#if picker}
		<p class="flex items-start gap-2 text-xs text-muted-foreground" role="status">
			<Icon name={picker.enabled ? 'circle-check' : 'circle-off'} size={14} />
			<span>{$t(reasonKey(picker.reason))}</span>
		</p>

		{#if picker.supported}
			<dl class="grid gap-x-4 gap-y-1 text-xs sm:grid-cols-[auto_1fr]">
				<dt class="text-muted-foreground">
					{$t('ui.pages.integrationsPage.desktopPicker.trust')}
				</dt>
				<dd>{$t(trustKey(picker.trust))}</dd>
				{#if picker.fingerprint}
					<dt class="text-muted-foreground">
						{$t('ui.pages.integrationsPage.desktopPicker.fingerprint')}
					</dt>
					<dd class="mono-data break-all">{picker.fingerprint}</dd>
				{/if}
			</dl>

			{#if confirming}
				<div class="rounded-lg border border-warning/40 bg-warning/5 p-3">
					<p class="text-xs text-warning">
						{$t('ui.pages.integrationsPage.desktopPicker.warning')}
					</p>
					<div class="mt-2 flex flex-wrap items-center gap-2">
						<Button size="sm" disabled={busy} onclick={() => turn(true)}>
							{$t('ui.pages.integrationsPage.desktopPicker.confirm')}
						</Button>
						<Button size="sm" variant="ghost" disabled={busy} onclick={() => (confirming = false)}>
							{$t('ui.common.cancel')}
						</Button>
					</div>
				</div>
			{:else}
				<div class="flex flex-wrap items-center gap-2">
					{#if picker.enabled}
						<Button size="sm" variant="outline" disabled={busy} onclick={() => turn(false)}>
							{$t('ui.pages.integrationsPage.desktopPicker.disable')}
						</Button>
					{:else}
						<Button size="sm" disabled={busy} onclick={() => (confirming = true)}>
							{$t('ui.pages.integrationsPage.desktopPicker.enable')}
						</Button>
						{#if picker.trust === 'trusted'}
							<Button size="sm" variant="outline" disabled={busy} onclick={removeTrust}>
								{$t('ui.pages.integrationsPage.desktopPicker.removeTrust')}
							</Button>
						{/if}
					{/if}
				</div>
			{/if}
		{/if}
	{/if}

	{#if picker?.supported && picker.manual && picker.trust !== 'trusted' && installing}
		<DesktopPickerTrustHelp
			manual={picker.manual}
			busy={busy || checking}
			oncheck={() => void checkAgain()}
		/>
	{/if}

	{#if picker?.supported && ((picker.enabled && picker.armed) || picker.cowork.trust === 'trusted')}
		<DesktopCoworkSection {picker} onupdate={(next) => (picker = next)} onreload={load} />
	{/if}

	{#if busy || checking}
		<p class="flex items-center gap-2 text-xs text-muted-foreground">
			<Icon name="loader" size={14} spin />
			{$t('ui.common.saving')}
		</p>
	{:else if failure}
		<p class="text-sm text-danger" role="alert">{failure}</p>
	{/if}
</section>
