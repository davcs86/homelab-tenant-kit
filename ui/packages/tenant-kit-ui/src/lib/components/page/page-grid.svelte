<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import { PAGE_GRID } from './block.js';

	// A workspace's panels (DESIGN §2.2): each child is one card in the next column; one that needs the row, a chart or
	// a table, takes `col-span-full`. Source order is reading order.
	let {
		ref = $bindable(null),
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> = $props();
</script>

<div bind:this={ref} data-slot="page-grid" class={cn(PAGE_GRID, className)} {...restProps}>
	{@render children?.()}
</div>
