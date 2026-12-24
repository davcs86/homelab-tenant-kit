<script lang="ts">
	import { DropdownMenu as MenuPrimitive } from 'bits-ui';
	import CheckIcon from '@lucide/svelte/icons/check';
	import type { Snippet } from 'svelte';
	import { cn, type WithoutChildrenOrChild } from '../../utils.js';
	import { MENU_ITEM } from './item-class.js';

	// A choice of a menu that is on or off, with a check when on. Ticking it keeps the menu open, so several can be
	// set in one visit.
	let {
		ref = $bindable(null),
		checked = $bindable(false),
		class: className,
		closeOnSelect = false,
		children: label,
		...restProps
	}: WithoutChildrenOrChild<MenuPrimitive.CheckboxItemProps> & { children: Snippet } = $props();
</script>

<MenuPrimitive.CheckboxItem
	bind:ref
	bind:checked
	data-slot="menu-checkbox-item"
	{closeOnSelect}
	class={cn(MENU_ITEM, className)}
	{...restProps}
>
	{#snippet children({ checked: on })}
		<span aria-hidden="true" class="grid size-4 shrink-0 place-items-center">
			{#if on}<CheckIcon class="size-4" />{/if}
		</span>
		<span class="min-w-0 flex-1">{@render label()}</span>
	{/snippet}
</MenuPrimitive.CheckboxItem>
