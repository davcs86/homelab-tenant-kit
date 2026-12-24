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

<!-- The buttons of a form, a sheet or a dialog, side by side while every label fits and each has 150 px; otherwise
     each on its own line, and a label wider than the row wraps inside its button. -->
<div
	bind:this={ref}
	data-slot="form-actions"
	class={cn(
		'flex flex-wrap gap-2 *:min-w-fit *:flex-[1_1_9.375rem] *:text-center *:whitespace-normal',
		className
	)}
	{...restProps}
>
	{@render children?.()}
</div>
