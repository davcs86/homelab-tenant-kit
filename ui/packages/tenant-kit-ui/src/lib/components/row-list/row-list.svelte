<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	// Things to act on, as rows in one card (COMPONENTS §5): a hairline between rows and none around them.
	let {
		ref = $bindable(null),
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLUListElement>> = $props();
</script>

<!-- Safari takes the list role from a list without markers. -->
<ul
	bind:this={ref}
	role="list"
	data-slot="row-list"
	class={cn(
		'divide-y rounded-(--radius-card-summary) border bg-card px-3.5 text-card-foreground',
		className
	)}
	{...restProps}
>
	{@render children?.()}
</ul>
