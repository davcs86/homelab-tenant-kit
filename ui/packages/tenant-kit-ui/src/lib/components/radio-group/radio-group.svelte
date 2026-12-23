<script lang="ts">
	import type { ComponentProps } from 'svelte';
	import { cn } from '../../utils.js';
	import { Fieldset } from '../fieldset/index.js';
	import { setRadioGroup } from './context.js';

	// A Fieldset of native radios (COMPONENTS §3): the browser moves the choice with the arrow keys, and the form
	// posts `name=value` without JavaScript.
	let {
		ref = $bindable(null),
		value = $bindable(''),
		name,
		disabled = false,
		onValueChange,
		class: className,
		...restProps
	}: ComponentProps<typeof Fieldset> & {
		value?: string;
		/** The radios' form field name. */
		name: string;
		disabled?: boolean;
		onValueChange?: (value: string) => void;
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

<Fieldset
	bind:ref
	data-slot="radio-group"
	class={cn('gap-2 *:[p]:mt-0', className)}
	{disabled}
	{...restProps}
/>
