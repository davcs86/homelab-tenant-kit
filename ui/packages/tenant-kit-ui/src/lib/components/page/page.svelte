<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import { PAGE_BLOCK, PAGE_COLUMNS } from './block.js';

	// A page's content (DESIGN §2, §2.1): one column, then two from 1280 px. Page.Main stands left and Page.Aside
	// right; every other child, the PageHeader first, spans both. 18 px separate its blocks. A workspace (`fluid`,
	// DESIGN §2.2) fills the main area at every width and lays its panels out in a Page.Grid.
	let {
		ref = $bindable(null),
		width = 'list',
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> & {
		/**
		 * Below 1280 px: `list` is 720 px at most (lists, detail pages), `form` 448 px (forms, settings pages). `fluid`
		 * (v1.8) is a workspace: the whole main area, at every width.
		 */
		width?: 'list' | 'form' | 'fluid';
	} = $props();
</script>

<div
	bind:this={ref}
	data-slot="page"
	data-width={width}
	class={cn(
		'flex flex-col gap-y-4.5 [&>[data-slot=page-header]]:mb-0',
		width === 'fluid'
			? 'w-full min-w-0'
			: [
					width === 'form' ? 'max-w-112' : 'max-w-180',
					PAGE_BLOCK,
					PAGE_COLUMNS,
					'xl:[&>:not([data-slot=page-main],[data-slot=page-aside])]:col-span-2'
				],
		className
	)}
	{...restProps}
>
	{@render children?.()}
</div>
