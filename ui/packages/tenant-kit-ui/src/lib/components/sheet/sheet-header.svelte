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

<!-- pr-14 keeps the title clear of the 48 px Close button. -->
<div
	bind:this={ref}
	data-slot="sheet-header"
	class={cn('flex min-h-(--control-height) flex-col justify-center gap-0.5 pr-14', className)}
	{...restProps}
>
	{@render children?.()}
</div>
