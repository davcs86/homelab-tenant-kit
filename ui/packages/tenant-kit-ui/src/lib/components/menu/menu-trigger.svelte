<script lang="ts">
	import { DropdownMenu as MenuPrimitive } from 'bits-ui';
	import EllipsisIcon from '@lucide/svelte/icons/ellipsis';
	import type { Snippet } from 'svelte';
	import { cn, type WithoutChildrenOrChild } from '../../utils.js';
	import { useMenu } from './context.js';
	import { buttonVariants, type ButtonSize, type ButtonVariant } from '../button/index.js';

	// The button that opens a menu. With `label` alone it is the 48 px icon button of a row's actions, named and
	// titled by it; with children it is a button with their text.
	let {
		ref = $bindable(null),
		class: className,
		label,
		variant = 'ghost',
		size,
		children,
		...restProps
	}: WithoutChildrenOrChild<MenuPrimitive.TriggerProps> & {
		/** The trigger's accessible name where it shows an icon only: "Actions for {thing}". */
		label?: string;
		variant?: ButtonVariant;
		size?: ButtonSize;
		children?: Snippet;
	} = $props();

	const menu = useMenu();
	$effect(() => {
		if (menu) menu.trigger = ref;
	});
</script>

<MenuPrimitive.Trigger
	bind:ref
	data-slot="menu-trigger"
	aria-label={children ? undefined : label}
	title={children ? undefined : label}
	class={cn(buttonVariants({ variant, size: size ?? (children ? 'default' : 'icon') }), className)}
	{...restProps}
>
	{#if children}
		{@render children()}
	{:else}
		<EllipsisIcon aria-hidden="true" class="size-5" />
	{/if}
</MenuPrimitive.Trigger>
