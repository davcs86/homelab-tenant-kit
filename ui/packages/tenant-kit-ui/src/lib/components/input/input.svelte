<script lang="ts">
	import type { HTMLInputAttributes, HTMLInputTypeAttribute } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import { fieldClass } from './field-class.js';

	type Props = WithElementRef<
		Omit<HTMLInputAttributes, 'type'> & { type?: Exclude<HTMLInputTypeAttribute, 'file'> },
		HTMLInputElement
	>;

	let {
		ref = $bindable(null),
		value = $bindable(),
		type,
		class: className,
		...restProps
	}: Props = $props();
</script>

<input
	bind:this={ref}
	data-slot="input"
	class={cn(fieldClass, 'h-(--control-height) px-3', className)}
	{type}
	bind:value
	{...restProps}
/>
