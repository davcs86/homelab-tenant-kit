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

<div
	bind:this={ref}
	data-slot="alert-title"
	class={cn(
		'min-w-0 leading-tight font-(--control-weight) wrap-anywhere [svg~&]:col-start-2',
		className
	)}
	{...restProps}
>
	{@render children?.()}
</div>
