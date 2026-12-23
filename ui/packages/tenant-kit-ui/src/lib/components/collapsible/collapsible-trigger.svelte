<script lang="ts">
	import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	let {
		ref = $bindable(null),
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLElement>> = $props();
</script>

<summary
	bind:this={ref}
	data-slot="collapsible-trigger"
	class={cn(
		'flex min-h-13 cursor-pointer list-none items-center gap-2 font-(--control-weight) group-data-row/collapsible:min-h-15 group-data-row/collapsible:py-2 [&::-webkit-details-marker]:hidden',
		className
	)}
	{...restProps}
>
	<span class="min-w-0 flex-1">{@render children?.()}</span>
	<!-- Turns when open; the turn moves only when the user allows motion. -->
	<ChevronDownIcon
		aria-hidden="true"
		class="size-4 shrink-0 group-open/collapsible:rotate-180 motion-safe:transition-transform"
	/>
</summary>
