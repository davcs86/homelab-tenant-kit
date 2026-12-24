<script lang="ts">
	import { DropdownMenu as MenuPrimitive } from 'bits-ui';
	import type { Snippet } from 'svelte';
	import { cn, type WithoutChildrenOrChild } from '../../utils.js';

	// The list of a menu, on the popover surface, at the end of its trigger. It does not animate.
	let {
		ref = $bindable(null),
		class: className,
		align = 'end',
		sideOffset = 4,
		children,
		...restProps
	}: WithoutChildrenOrChild<MenuPrimitive.ContentProps> & { children: Snippet } = $props();
</script>

<MenuPrimitive.Portal>
	<MenuPrimitive.Content
		bind:ref
		data-slot="menu-content"
		{align}
		{sideOffset}
		class={cn(
			'z-50 max-h-(--bits-dropdown-menu-content-available-height) max-w-[calc(100vw-2rem)] min-w-48 overflow-y-auto rounded-(--radius-control) border bg-popover p-1 text-(length:--font-size-secondary) text-popover-foreground shadow-(--shadow-menu) outline-none',
			className
		)}
		{...restProps}
	>
		{@render children()}
	</MenuPrimitive.Content>
</MenuPrimitive.Portal>
