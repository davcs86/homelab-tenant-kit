<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLFieldsetAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import { setRadioGroup } from './context.js';

	// A fieldset of native radios (COMPONENTS §3): the browser moves the choice with the arrow keys, and the form
	// posts `name=value` without JavaScript.
	let {
		ref = $bindable(null),
		value = $bindable(''),
		name,
		legend,
		disabled = false,
		onValueChange,
		class: className,
		children,
		...restProps
	}: WithElementRef<Omit<HTMLFieldsetAttributes, 'children'>, HTMLFieldSetElement> & {
		value?: string;
		/** The radios' form field name. */
		name: string;
		/** Names the group; shown above the rows. */
		legend: string;
		disabled?: boolean;
		onValueChange?: (value: string) => void;
		children: Snippet;
	} = $props();

	setRadioGroup({
		get name() {
			return name;
		},
		get value() {
			return value;
		},
		get disabled() {
			return disabled;
		},
		select(next) {
			value = next;
			onValueChange?.(next);
		}
	});
</script>

<fieldset
	bind:this={ref}
	data-slot="radio-group"
	class={cn('grid w-full min-w-0 gap-2', className)}
	{disabled}
	{...restProps}
>
	<legend class="mb-2 text-(length:--font-size-secondary-sm) text-muted-foreground">
		{legend}
	</legend>
	{@render children()}
</fieldset>
