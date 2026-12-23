<script lang="ts">
	import type { HTMLDetailsAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	// A native details/summary (COMPONENTS §5), so it opens and closes without JavaScript; drawn as the disclosure
	// card, or with `row` as a row of a RowList, which has the border. `open` binds, and sets the group that is open by
	// default.
	let {
		ref = $bindable(null),
		open = $bindable(false),
		row = false,
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLDetailsAttributes, HTMLDetailsElement> & { row?: boolean } = $props();
</script>

<details
	bind:this={ref}
	bind:open
	data-slot="collapsible"
	data-row={row || undefined}
	class={cn(
		'group/collapsible',
		!row && 'rounded-(--radius-card-summary) border bg-card px-3.5 text-card-foreground',
		className
	)}
	{...restProps}
>
	{@render children?.()}
</details>
