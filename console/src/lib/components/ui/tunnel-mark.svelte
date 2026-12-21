<script lang="ts">
	import {
		logoPathTransform,
		providerLogoIsColored,
		providerLogoPath,
		providerLogoSrc,
		providerMonogram
	} from '$lib/provider-logo';

	interface Props {
		markId: string;
		label: string;
		x: number;
		y: number;
		size: number;
		muted?: boolean;
	}

	let { markId, label, x, y, size, muted = false }: Props = $props();

	const path = $derived(providerLogoPath(markId));
	const src = $derived(path ? null : providerLogoSrc(markId));
	const ink = $derived(muted ? 'var(--muted)' : 'var(--ink)');
</script>

{#if path}
	<g transform={logoPathTransform(path, x, y, size)}>
		{#each path.d as segment (segment)}
			<path d={segment} fill={ink} fill-rule="evenodd" clip-rule="evenodd" />
		{/each}
	</g>
{:else if src}
	<image
		href={src}
		x={x - size / 2}
		y={y - size / 2}
		width={size}
		height={size}
		preserveAspectRatio="xMidYMid meet"
		class={providerLogoIsColored(markId) ? '' : 'dark:invert'}
	/>
{:else}
	<text
		{x}
		y={y + 1}
		text-anchor="middle"
		dominant-baseline="middle"
		font-size={size * 0.62}
		font-weight="600"
		fill={ink}>{providerMonogram(label)}</text
	>
{/if}
