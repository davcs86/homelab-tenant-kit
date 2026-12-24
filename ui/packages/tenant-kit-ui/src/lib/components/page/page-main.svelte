<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import { PAGE_COLUMN } from './block.js';

	// The left column: what the person came to do (DESIGN §2.1). First in the source, as it is read first.
	let {
		ref = $bindable(null),
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> = $props();
</script>

<div bind:this={ref} data-slot="page-main" class={cn(PAGE_COLUMN, className)} {...restProps}>
	{@render children?.()}
</div>
