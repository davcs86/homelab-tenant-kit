<script lang="ts" module>
	import type { Snippet } from 'svelte';

	export type RowListTextProps = {
		title: string;
		/** The muted line under the title: it wraps between the elements given first, and inside one only at need. */
		detail?: Snippet;
	};
</script>

<script lang="ts">
	let { title, detail }: RowListTextProps = $props();
</script>

<span data-slot="row-list-text" class="min-w-0 flex-1 basis-40 wrap-anywhere">
	<span class="block text-(length:--font-size-body) font-(--control-weight)">{title}</span>
	{#if detail}
		<span
			class="flex flex-wrap gap-x-3 text-(length:--font-size-secondary) font-normal text-muted-foreground"
		>
			{@render detail()}
		</span>
	{/if}
</span>
