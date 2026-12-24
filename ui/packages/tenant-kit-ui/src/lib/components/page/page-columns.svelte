<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import { isEmbed } from '../../patterns/drawer.js';
	import { PAGE_COLUMNS } from './block.js';

	// The two columns inside the form of a FormFrame: Page.Main with the primary fields, Page.Aside with the optional
	// ones, then FormActions, which stands under the left column. In a sheet and below 1280 px it is one column.
	let {
		ref = $bindable(null),
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> = $props();

	const embed = isEmbed();
</script>

<div
	bind:this={ref}
	data-slot="page-columns"
	class={cn(
		'contents gap-y-[inherit]',
		!embed && [PAGE_COLUMNS, 'xl:grid-rows-[auto_1fr] xl:[&>[data-slot=page-aside]]:row-span-2'],
		className
	)}
	{...restProps}
>
	{@render children?.()}
</div>
