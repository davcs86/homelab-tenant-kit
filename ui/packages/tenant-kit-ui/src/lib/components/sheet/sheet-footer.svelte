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

<!-- Done/Save and Cancel side by side at equal width while each gets 150 px of the default text size (from a 340 px
     screen), else stacked: at 200 % text they stack rather than scroll sideways. -->
<div
	bind:this={ref}
	data-slot="sheet-footer"
	class={cn('mt-auto grid grid-cols-[repeat(auto-fit,minmax(9.375rem,1fr))] gap-2', className)}
	{...restProps}
>
	{@render children?.()}
</div>
