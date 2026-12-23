<script lang="ts">
	import { Toggle as TogglePrimitive } from 'bits-ui';
	import CheckIcon from '@lucide/svelte/icons/check';
	import { cn } from '../../utils.js';
	import { toggleClass } from './variants.js';

	let {
		ref = $bindable(null),
		pressed = $bindable(false),
		class: className,
		children: label,
		...restProps
	}: TogglePrimitive.RootProps = $props();
</script>

<TogglePrimitive.Root
	bind:ref
	bind:pressed
	data-slot="toggle"
	class={cn(toggleClass, className)}
	{...restProps}
>
	{#snippet children(state)}
		<!-- The check before the label: the pressed state is never colour alone. -->
		{#if state.pressed}<CheckIcon aria-hidden="true" class="size-3.5" />{/if}
		{@render label?.(state)}
	{/snippet}
</TogglePrimitive.Root>
