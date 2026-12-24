<script lang="ts">
	import { DropdownMenu as MenuPrimitive } from 'bits-ui';
	import type { Snippet } from 'svelte';
	import { cn, type WithoutChildrenOrChild } from '../../utils.js';
	import { MENU_ITEM } from './item-class.js';

	// An action of a menu: choosing it closes the menu and calls `onSelect`. `destructive` gives it the colour of a
	// destructive action; its words still say what it does.
	let {
		ref = $bindable(null),
		class: className,
		destructive = false,
		children,
		...restProps
	}: WithoutChildrenOrChild<MenuPrimitive.ItemProps> & {
		destructive?: boolean;
		children: Snippet;
	} = $props();
</script>

<MenuPrimitive.Item
	bind:ref
	data-slot="menu-item"
	class={cn(
		MENU_ITEM,
		destructive && 'text-destructive data-highlighted:text-destructive',
		className
	)}
	{...restProps}
>
	{@render children()}
</MenuPrimitive.Item>
