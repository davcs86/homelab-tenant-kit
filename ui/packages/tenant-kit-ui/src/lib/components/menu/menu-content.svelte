<script lang="ts">
	import { DropdownMenu as MenuPrimitive } from 'bits-ui';
	import type { Snippet } from 'svelte';
	import { cn, type WithoutChildrenOrChild } from '../../utils.js';
	import { useMenu } from './context.js';

	// The list of a menu, on the popover surface, at the end of its trigger. It does not animate.
	let {
		ref = $bindable(null),
		class: className,
		align = 'end',
		sideOffset = 4,
		children,
		...restProps
	}: WithoutChildrenOrChild<MenuPrimitive.ContentProps> & { children: Snippet } = $props();

	// Named by its trigger unless the app names it, and in the page's main landmark like it; not in a sheet or a
	// dialog, which would cut it off.
	const menu = useMenu();
	const trigger = $derived(menu?.trigger);
	const around = $derived(trigger?.closest('main, [role=dialog], [role=alertdialog]'));
</script>

<MenuPrimitive.Portal to={around?.matches('main') ? around : undefined}>
	<MenuPrimitive.Content
		bind:ref
		data-slot="menu-content"
		aria-labelledby={restProps['aria-label'] ? undefined : trigger?.id}
		{align}
		{sideOffset}
		class={cn(
			'z-50 max-h-(--bits-dropdown-menu-content-available-height) max-w-[calc(100vw-2rem)] min-w-[min(--spacing(48),calc(100vw-2rem))] overflow-y-auto rounded-(--radius-control) border bg-popover p-1 text-(length:--font-size-secondary) text-popover-foreground shadow-(--shadow-menu) outline-none',
			className
		)}
		{...restProps}
	>
		{@render children()}
	</MenuPrimitive.Content>
</MenuPrimitive.Portal>
