<script lang="ts">
	import type { HTMLInputAttributes, HTMLInputTypeAttribute } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import { fieldClass } from './field-class.js';

	type Props = WithElementRef<
		Omit<HTMLInputAttributes, 'type'> & { type?: Exclude<HTMLInputTypeAttribute, 'file'> },
		HTMLInputElement
	>;

	// The parts of the browser's own date go on to the next line where they do not fit, as at 200 % text on a phone.
	const PARTED =
		'h-(--control-height) min-h-fit py-1.5 [&::-webkit-datetime-edit-fields-wrapper]:flex [&::-webkit-datetime-edit-fields-wrapper]:flex-wrap [&::-webkit-datetime-edit-fields-wrapper]:items-baseline';
	const PARTED_TYPES = ['date', 'time', 'datetime-local', 'month', 'week'];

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
	class={cn(
		fieldClass,
		'px-3',
		PARTED_TYPES.includes(type ?? '') ? PARTED : 'h-(--control-height)',
		className
	)}
	{type}
	bind:value
	{...restProps}
/>
