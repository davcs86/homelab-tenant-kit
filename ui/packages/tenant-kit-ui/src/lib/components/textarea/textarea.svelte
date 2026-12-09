<script lang="ts">
	import type { HTMLTextareaAttributes } from 'svelte/elements';
	import { cn, type WithElementRef, type WithoutChildren } from '../../utils.js';
	import { fieldClass } from '../input/field-class.js';

	let {
		ref = $bindable(null),
		value = $bindable(),
		class: className,
		...restProps
	}: WithoutChildren<WithElementRef<HTMLTextareaAttributes, HTMLTextAreaElement>> = $props();
</script>

<textarea
	bind:this={ref}
	data-slot="textarea"
	class={cn(fieldClass, 'min-h-24 resize-y p-3', className)}
	bind:value
	{...restProps}></textarea>
