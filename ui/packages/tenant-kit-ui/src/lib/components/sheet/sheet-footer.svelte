<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	let {
		ref = $bindable(null),
		class: className,
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> = $props();
</script>

<!-- Done/Save and Cancel side by side at equal width; stacked below 340 px. -->
<div
	bind:this={ref}
	data-slot="sheet-footer"
	class={cn('mt-auto flex flex-col gap-2 min-[340px]:flex-row *:min-[340px]:flex-1', className)}
	{...restProps}
>
	{@render children?.()}
</div>
