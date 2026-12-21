<script lang="ts" generics="T extends string">
	import { onMount, tick } from 'svelte';
	import { spring } from 'svelte/motion';

	import { cn } from '$lib/utils';
	import { prefersReducedMotion, TAB_SPRING, thumbTarget } from '$lib/tab-motion';
	import Icon, { type IconName } from '$lib/components/ui/icon.svelte';

	// Segmented is the one control for a small exclusive choice, such as the
	// All / On / Off status filter: a card-like strip with a thumb that
	// slides under the active segment, with the arrow keys moving the
	// selection like a native radio group.
	type SegmentOption = {
		value: T;
		label: string;
		icon?: IconName;
		count?: number;
	};

	interface Props {
		value: T;
		options: SegmentOption[];
		ariaLabel: string;
		class?: string;
		onchange?: (value: T) => void;
		iconOnly?: boolean;
		disabled?: boolean;
	}

	let {
		value = $bindable(),
		options,
		ariaLabel,
		class: className = '',
		onchange,
		iconOnly = false,
		disabled = false
	}: Props = $props();

	let track: HTMLDivElement | null = $state(null);
	let thumbReady = $state(false);
	let reduced = $state(false);
	let measuredKey = '';
	const thumb = spring({ left: 0, width: 0 }, TAB_SPRING);

	function measure(hard: boolean, key = '') {
		if (!hard && measuredKey === key) return;
		measuredKey = key;
		const root = track;
		if (!root) return;
		const active = root.querySelector<HTMLButtonElement>('[role="radio"][data-active="true"]');
		if (!active) return;
		const target = thumbTarget([{ left: active.offsetLeft, width: active.offsetWidth }], 0);
		if (hard) {
			const { stiffness, damping } = thumb;
			thumb.stiffness = 1;
			thumb.damping = 1;
			void thumb.set(target);
			thumb.stiffness = stiffness;
			thumb.damping = damping;
		} else {
			void thumb.set(target);
		}
		thumbReady = true;
		if (root.scrollWidth > root.clientWidth) {
			active.scrollIntoView({
				block: 'nearest',
				inline: 'nearest',
				behavior: reduced ? 'auto' : 'smooth'
			});
		}
	}

	function select(next: T) {
		value = next;
		onchange?.(next);
	}

	function handleKeydown(event: KeyboardEvent, index: number) {
		if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(event.key)) return;
		event.preventDefault();
		const step = event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 1;
		const next = options[(index + step + options.length) % options.length];
		if (!next) return;
		select(next.value);
		const target = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
		target?.parentElement
			?.querySelectorAll<HTMLButtonElement>('[role="radio"]')
			[options.indexOf(next)]?.focus();
	}

	onMount(() => {
		reduced = prefersReducedMotion();
		if (reduced) {
			thumb.stiffness = 1;
			thumb.damping = 1;
		}
		measure(true);
		const onResize = () => measure(true);
		window.addEventListener('resize', onResize);
		return () => window.removeEventListener('resize', onResize);
	});

	const thumbKey = $derived(`${String(value)} ${options.map((option) => option.label).join(' ')}`);

	$effect(() => {
		const key = thumbKey;
		void tick().then(() => measure(false, key));
	});
</script>

<div
	class={cn('tab-track shrink-0', className)}
	role="radiogroup"
	aria-label={ariaLabel}
	bind:this={track}
>
	<div
		class="tab-thumb"
		aria-hidden="true"
		style="left: {$thumb.left}px; width: {$thumb.width}px; opacity: {thumbReady ? 1 : 0};"
	></div>
	{#each options as option, index (option.value)}
		{@const active = value === option.value}
		<button
			type="button"
			role="radio"
			aria-checked={active}
			data-active={active}
			tabindex={active ? 0 : -1}
			aria-label={iconOnly ? option.label : undefined}
			title={iconOnly ? option.label : undefined}
			{disabled}
			class={cn('tab-seg', iconOnly && 'px-2')}
			onclick={() => select(option.value)}
			onkeydown={(event) => handleKeydown(event, index)}
		>
			{#if option.icon}<Icon name={option.icon} size={13} />{/if}
			{#if !iconOnly}{option.label}{/if}
			{#if option.count !== undefined}
				<span class="font-mono text-[0.65rem] opacity-70">{option.count}</span>
			{/if}
		</button>
	{/each}
</div>
