<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import { PAGE_COLUMN } from './block.js';

	// The right column: what supports the task (DESIGN §2.1). After Page.Main in the source.
	let {
		ref = $bindable(null),
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> = $props();
</script>

<div bind:this={ref} data-slot="page-aside" class={cn(PAGE_COLUMN, className)} {...restProps}>
	{@render children?.()}
</div>
