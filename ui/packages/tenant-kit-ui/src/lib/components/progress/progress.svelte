<script lang="ts">
	import type { HTMLProgressAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	// A native progress element: it renders its value without JavaScript and without an inline style. An 8 px
	// track; no value (null) is indeterminate. Name it (aria-label or a label) and show the value in words beside it.
	let {
		ref = $bindable(null),
		value,
		max = 100,
		class: className,
		...restProps
	}: WithElementRef<Omit<HTMLProgressAttributes, 'value'>, HTMLProgressElement> & {
		value?: number | null;
	} = $props();
</script>

<progress
	bind:this={ref}
	data-slot="progress"
	value={value ?? undefined}
	{max}
	class={cn(
		'block h-2 w-full appearance-none overflow-hidden rounded-(--radius-pill) bg-muted [&::-moz-progress-bar]:bg-primary [&::-webkit-progress-bar]:bg-muted [&::-webkit-progress-value]:bg-primary',
		className
	)}
	{...restProps}
></progress>
