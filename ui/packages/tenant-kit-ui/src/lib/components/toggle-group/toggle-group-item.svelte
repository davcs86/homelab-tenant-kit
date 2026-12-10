<script lang="ts">
	import { ToggleGroup as ToggleGroupPrimitive } from 'bits-ui';
	import CheckIcon from '@lucide/svelte/icons/check';
	import type { Snippet } from 'svelte';
	import { cn, type WithoutChildrenOrChild } from '../../utils.js';
	import { toggleClass } from '../toggle/variants.js';

	let {
		ref = $bindable(null),
		class: className,
		children: label,
		...restProps
	}: WithoutChildrenOrChild<ToggleGroupPrimitive.ItemProps> & { children?: Snippet } = $props();
</script>

<ToggleGroupPrimitive.Item
	bind:ref
	data-slot="toggle-group-item"
	class={cn(toggleClass, className)}
	{...restProps}
>
	{#snippet children({ pressed })}
		<!-- The check before the label: the pressed state is never colour alone. -->
		{#if pressed}<CheckIcon aria-hidden="true" class="size-3.5" />{/if}
		{@render label?.()}
	{/snippet}
</ToggleGroupPrimitive.Item>
