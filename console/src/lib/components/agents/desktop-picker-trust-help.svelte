<script lang="ts">
	import { t } from 'svelte-i18n';

	import Button from '$lib/components/ui/button.svelte';
	import type { DesktopPickerManual } from '$lib/types';

	// The picker's own trust lives in the user's store, so these are the steps to install Relo's
	// certificate there when the machine could not be asked itself. Every command and both
	// fingerprints come from the daemon; the console adds only the words around them.
	interface Props {
		manual: DesktopPickerManual;
		busy: boolean;
		oncheck: () => void;
	}

	let { manual, busy, oncheck }: Props = $props();

	let copied = $state(false);

	async function copy(text: string) {
		try {
			await navigator.clipboard.writeText(text);
			copied = true;
			setTimeout(() => (copied = false), 2000);
		} catch {
			// The text is on screen to select by hand.
		}
	}
</script>

<div class="space-y-2 rounded-lg border border-border bg-sunken p-3">
	<h5 class="text-xs font-semibold">
		{$t('ui.pages.integrationsPage.desktopPicker.cowork.manualTitle')}
	</h5>
	<p class="text-xs text-muted-foreground">
		{$t('ui.pages.integrationsPage.desktopPicker.manualInstallIntro')}
	</p>
	{#if manual.os === 'linux'}
		<p class="text-xs text-muted-foreground">
			{$t('ui.pages.integrationsPage.desktopPicker.manualLinuxPrerequisites')}
		</p>
	{/if}
	<dl class="grid gap-x-4 gap-y-1 text-xs sm:grid-cols-[auto_1fr]">
		<dt class="text-muted-foreground">
			{$t('ui.pages.integrationsPage.desktopPicker.cowork.manualPath')}
		</dt>
		<dd class="mono-data break-all">{manual.cert_path}</dd>
		<dt class="text-muted-foreground">
			{$t('ui.pages.integrationsPage.desktopPicker.fingerprint')}
		</dt>
		<dd class="mono-data break-all">{manual.sha256}</dd>
	</dl>
	<pre
		class="mono-data overflow-x-auto whitespace-pre-wrap break-all text-xs">{manual.install}</pre>
	<div class="flex flex-wrap items-center gap-2">
		<Button size="sm" variant="outline" onclick={() => void copy(manual.install)}>
			{copied ? $t('ui.common.copied') : $t('ui.common.copy')}
		</Button>
		<a
			class="text-xs text-accent-strong underline"
			href={manual.docs_url}
			target="_blank"
			rel="noopener noreferrer"
		>
			{$t('ui.pages.integrationsPage.desktopPicker.cowork.manualGuide')}
		</a>
		<Button size="sm" variant="ghost" disabled={busy} onclick={oncheck}>
			{$t('ui.pages.integrationsPage.desktopPicker.cowork.manualCheckAgain')}
		</Button>
	</div>
</div>
