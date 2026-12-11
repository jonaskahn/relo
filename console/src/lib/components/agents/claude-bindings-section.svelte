<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from 'svelte-i18n';

	import { api } from '$lib/api';
	import {
		bindingBody,
		newBinding,
		targetFromValue,
		targetValue,
		unboundOfficial
	} from '$lib/claude-bindings';
	import Button from '$lib/components/ui/button.svelte';
	import Icon from '$lib/components/ui/icon.svelte';
	import Select from '$lib/components/ui/select.svelte';
	import FieldSwitch from '$lib/components/ui/field-switch.svelte';
	import { integrationPath } from '$lib/integration-actions';
	import type {
		ClaudeBinding,
		ClaudeBindingEntry,
		ClaudeBindings,
		ClaudeBindingsUpdate,
		ClaudeOfficialModel,
		IntegrationView
	} from '$lib/types';

	// Both Claude clients use the daemon's effective mappings in proxy mode.
	interface Props {
		agent: IntegrationView;
	}

	let { agent }: Props = $props();

	let loaded = $state<ClaudeBindings | null>(null);
	let loading = $state(true);
	let saving = $state(false);
	let failure = $state('');
	let pickModel = $state('');
	let pickTarget = $state('');

	const entries = $derived(loaded?.bindings ?? []);
	const targetOptions = $derived([
		{
			value: targetValue({ kind: 'native' }),
			label: $t('ui.pages.integrationsPage.claudeBindingsNative')
		},
		...(loaded?.targets ?? []).map((option) => ({
			value: targetValue(option),
			label: option.label
		}))
	]);
	const modelOptions = $derived(
		unboundOfficial(loaded?.official ?? [], entries).map((model) => ({
			value: model.id,
			label: model.id
		}))
	);
	const directionOptions = $derived([
		{ value: 'replace', label: $t('ui.pages.integrationsPage.claudeBindingsReplace') },
		{ value: 'fallback', label: $t('ui.pages.integrationsPage.claudeBindingsFallback') }
	]);
	const failureOptions = $derived([
		{ value: 'none', label: $t('ui.pages.integrationsPage.claudeBindingsOnFailureNone') },
		{ value: 'native', label: $t('ui.pages.integrationsPage.claudeBindingsOnFailureNative') }
	]);

	onMount(() => {
		void load();
	});

	async function load() {
		loading = true;
		failure = '';
		try {
			loaded = await api<ClaudeBindings>(integrationPath(agent.id, 'bindings'));
		} catch (error) {
			failure = error instanceof Error ? error.message : String(error);
		} finally {
			loading = false;
		}
	}

	async function write(update: ClaudeBindingsUpdate) {
		saving = true;
		failure = '';
		try {
			loaded = await api<ClaudeBindings>(integrationPath(agent.id, 'bindings'), {
				method: 'POST',
				body: JSON.stringify(update)
			});
		} catch (error) {
			failure = error instanceof Error ? error.message : String(error);
		} finally {
			saving = false;
		}
	}

	function change(entry: ClaudeBindingEntry, patch: Partial<ClaudeBinding>) {
		void write({ set: [bindingBody({ ...entry, ...patch })] });
	}

	function add() {
		const target = targetFromValue(pickTarget);
		if (!pickModel || !target) return;
		void write({ set: [newBinding(pickModel, target)] }).then(() => {
			if (!failure) {
				pickModel = '';
				pickTarget = '';
			}
		});
	}

	function setDefault(model: ClaudeOfficialModel, value: string) {
		if (value === 'automatic') {
			void write({ remove: [model.id] });
			return;
		}
		const target = targetFromValue(value);
		if (target) {
			const existing = entries.find((entry) => entry.native_id === model.id);
			void write({
				set: [
					existing
						? bindingBody({ ...existing, target, enabled: true })
						: newBinding(model.id, target)
				]
			});
		}
	}

	function effectiveLabel(model: ClaudeOfficialModel): string {
		const target = model.effective_target;
		if (!target) return $t('ui.pages.integrationsPage.claudeBindingsNative');
		return (
			loaded?.targets.find((option) => targetValue(option) === targetValue(target))?.label ??
			model.default_target?.label ??
			targetValue(target)
		);
	}

	function mappingOptions(binding: ClaudeBindingEntry | undefined) {
		const options = [
			{ value: 'automatic', label: $t('ui.pages.integrationsPage.claudeBindingsDefault') },
			...targetOptions
		];
		if (binding && !options.some((option) => option.value === targetValue(binding.target))) {
			options.push({ value: targetValue(binding.target), label: targetValue(binding.target) });
		}
		return options;
	}

	function stateKey(state: ClaudeBindingEntry['state']): string {
		switch (state) {
			case 'dangling':
				return 'ui.pages.integrationsPage.claudeBindingsStateDangling';
			case 'disabled':
				return 'ui.pages.integrationsPage.claudeBindingsStateDisabled';
			default:
				return 'ui.pages.integrationsPage.claudeBindingsStateBound';
		}
	}
</script>

<section class="space-y-3 pt-4">
	<div class="min-w-0">
		<h3 class="text-sm font-semibold">{$t('ui.pages.integrationsPage.claudeBindingsTitle')}</h3>
	</div>

	{#if loading}
		<p class="flex items-center gap-2 text-xs text-muted-foreground">
			<Icon name="loader" size={14} spin />
			{$t('ui.common.loading')}
		</p>
	{:else if loaded}
		<FieldSwitch
			id={`${agent.id}-automatic-bindings`}
			label={$t('ui.pages.integrationsPage.claudeBindingsAutomatic')}
			description={$t('ui.pages.integrationsPage.claudeBindingsAutomaticHint')}
			checked={loaded.automatic}
			disabled={saving}
			onCheckedChange={(automatic) => void write({ automatic })}
		/>
		{#each loaded.official as model (model.id)}
			{@const binding = entries.find((entry) => entry.native_id === model.id)}
			<div class="space-y-2 rounded-lg border border-border p-3">
				<code class="block break-all text-xs" title={model.id}>{model.id}</code>
				<Select
					options={mappingOptions(binding)}
					value={binding ? targetValue(binding.target) : 'automatic'}
					disabled={saving}
					ariaLabel={`${model.id}: ${$t('ui.pages.integrationsPage.claudeBindingsTarget')}`}
					onValueChange={(value) => setDefault(model, value)}
				/>
				<p class="break-all text-xs text-muted-foreground">
					{$t('ui.pages.integrationsPage.claudeBindingsDefault')}: {model.default_target?.label ??
						$t('ui.pages.integrationsPage.claudeBindingsNative')}
				</p>
				<p class="break-all text-xs text-muted-foreground">{effectiveLabel(model)}</p>
				{#if binding && binding.target.kind !== 'native'}
					<FieldSwitch
						id={`${agent.id}-${model.id}-binding`}
						label={$t('ui.pages.integrationsPage.claudeBindingsReplace')}
						checked={binding.enabled}
						disabled={saving}
						onCheckedChange={(enabled) => change(binding, { enabled })}
					/>
					<span class="text-xs text-muted-foreground">{$t(stateKey(binding.state))}</span>
					<div class="grid gap-2 sm:grid-cols-2">
						<Select
							options={directionOptions}
							value={binding.direction}
							disabled={saving}
							ariaLabel={$t('ui.pages.integrationsPage.claudeBindingsDirection')}
							onValueChange={(next) =>
								change(binding, { direction: next === 'fallback' ? 'fallback' : 'replace' })}
						/>
						{#if binding.direction === 'replace'}
							<Select
								options={failureOptions}
								value={binding.on_failure}
								disabled={saving}
								ariaLabel={$t('ui.pages.integrationsPage.claudeBindingsOnFailure')}
								onValueChange={(next) =>
									change(binding, { on_failure: next === 'native' ? 'native' : 'none' })}
							/>
						{/if}
					</div>
				{/if}
			</div>
		{/each}

		<div class="grid gap-2 sm:grid-cols-2">
			<Select
				options={modelOptions}
				bind:value={pickModel}
				disabled={saving || modelOptions.length === 0}
				placeholder={$t('ui.pages.integrationsPage.claudeBindingsChooseModel')}
				ariaLabel={$t('ui.pages.integrationsPage.claudeBindingsModel')}
			/>
			<Select
				options={targetOptions}
				bind:value={pickTarget}
				disabled={saving || targetOptions.length === 0}
				placeholder={$t('ui.pages.integrationsPage.claudeBindingsChooseTarget')}
				ariaLabel={$t('ui.pages.integrationsPage.claudeBindingsTarget')}
			/>
		</div>
		<Button size="sm" disabled={saving || !pickModel || !pickTarget} onclick={add}>
			{$t('ui.pages.integrationsPage.claudeBindingsAdd')}
		</Button>

		<p class="flex items-start gap-2 text-xs text-muted-foreground">
			<Icon name="info-circle" size={14} />
			<span>{$t('ui.pages.integrationsPage.claudeBindingsCaveat')}</span>
		</p>
	{/if}

	{#if saving}
		<p class="flex items-center gap-2 text-xs text-muted-foreground">
			<Icon name="loader" size={14} spin />
			{$t('ui.common.saving')}
		</p>
	{:else if failure}
		<p class="text-sm text-danger" role="alert">{failure}</p>
	{/if}
</section>
