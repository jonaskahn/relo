<script lang="ts">
	import { providerLogoIsColored, providerLogoSrc } from '$lib/provider-logo';

	interface Props {
		id: string;
		label: string;
		size?: 'xs' | 'sm' | 'md';
		round?: boolean;
	}

	let { id, label, size = 'md', round = false }: Props = $props();

	const box: Record<string, string> = { xs: 'size-6', sm: 'size-9', md: 'size-11' };
	const glyph: Record<string, string> = { xs: 'size-3.5', sm: 'size-6', md: 'size-6' };

	const logo = $derived(providerLogoSrc(id));
	const radius = $derived(
		round ? 'rounded-full' : size === 'xs' ? 'rounded-xl rounded-lg' : 'rounded-xl'
	);
	const mask = $derived(logo && !providerLogoIsColored(id) ? `url(${logo})` : '');
</script>

<span
	class="flex shrink-0 items-center justify-center bg-card shadow-float-1 text-sm font-semibold text-muted-foreground {box[
		size
	]} {radius}"
	aria-hidden="true"
>
	{#if mask}
		<span
			class="{glyph[size]} bg-foreground"
			style="mask-image:{mask};mask-size:contain;mask-repeat:no-repeat;mask-position:center;-webkit-mask-image:{mask};-webkit-mask-size:contain;-webkit-mask-repeat:no-repeat"
		></span>
	{:else if logo}
		<img src={logo} alt="" class="{glyph[size]} object-contain" loading="lazy" />
	{:else}
		{label.slice(0, 1).toUpperCase()}
	{/if}
</span>
