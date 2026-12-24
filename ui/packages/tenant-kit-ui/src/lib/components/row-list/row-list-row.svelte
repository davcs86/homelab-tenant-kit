<script lang="ts">
	import type { HTMLLiAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import Text, { type RowListTextProps } from './row-list-text.svelte';

	// A row that does not open; its action (children) stands at the end, and under the text where both do not fit.
	let {
		ref = $bindable(null),
		title,
		detail,
		class: className,
		children,
		...restProps
	}: WithElementRef<Omit<HTMLLiAttributes, 'title'>, HTMLLIElement> & RowListTextProps = $props();
</script>

<li
	bind:this={ref}
	data-slot="row-list-row"
	class={cn(
		'flex flex-wrap items-center gap-x-3 gap-y-2 py-2',
		detail ? 'min-h-15' : 'min-h-14',
		className
	)}
	{...restProps}
>
	<Text {title} {detail} />
	{@render children?.()}
</li>
