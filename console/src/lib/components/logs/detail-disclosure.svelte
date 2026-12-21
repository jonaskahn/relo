<script lang="ts">
	import type { Snippet } from 'svelte';

	import Icon from '$lib/components/ui/icon.svelte';

	interface Props {
		open?: boolean;
		title: string;
		children: Snippet;
	}

	let { open = false, title, children }: Props = $props();
</script>

<details {open} class="group rounded-lg bg-surface shadow-float-1">
	<summary
		class="flex cursor-pointer select-none items-center gap-2 px-4 py-3 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground"
	>
		<Icon
			name="chevron-right"
			size={12}
			class="shrink-0 transition-transform duration-200 group-open:rotate-90"
		/>
		{title}
	</summary>
	{@render children()}
</details>
