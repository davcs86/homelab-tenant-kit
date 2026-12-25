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

<!-- The words and the mark are one line of the wrapping box, in its middle: so the mark can stand at the top of it.
     The gap does not grow with the text, which needs the room. -->
<summary
	bind:this={ref}
	data-slot="collapsible-trigger"
	class={cn(
		'flex min-h-13 cursor-pointer list-none flex-wrap content-center items-start gap-[8px] py-2 font-(--control-weight) group-data-row/collapsible:min-h-15 group-data-row/collapsible:items-center [&::-webkit-details-marker]:hidden',
		className
	)}
	{...restProps}
>
	<span class="min-w-0 flex-1 wrap-break-word">{@render children?.()}</span>
	<!-- Turns when open; the turn moves only when the user allows motion. -->
	<ChevronDownIcon
		aria-hidden="true"
		class="mt-[calc((1lh-1rem)/2)] size-4 shrink-0 group-open/collapsible:rotate-180 group-data-row/collapsible:mt-0 motion-safe:transition-transform"
	/>
</summary>
