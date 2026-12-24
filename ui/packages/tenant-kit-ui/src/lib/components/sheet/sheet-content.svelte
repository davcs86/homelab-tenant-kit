<script lang="ts" module>
	import { tv } from 'tailwind-variants';

	/** `bottom` is the design system's sheet; `right` is a full-height panel for a wide screen. */
	export type SheetSide = 'bottom' | 'right';

	// Motion (open only, and only when the user allows it) is in tailwind.css, keyed on data-slot and data-side.
	const sheetVariants = tv({
		base: 'fixed z-50 flex flex-col gap-3.5 overflow-y-auto bg-card text-(length:--font-size-body) text-card-foreground shadow-(--shadow-sheet) outline-none',
		variants: {
			side: {
				bottom:
					'inset-x-0 bottom-0 mx-auto max-h-[92dvh] w-full max-w-120 rounded-t-(--radius-sheet) border-t px-4 pt-2.5 pb-[calc(--spacing(5)+env(safe-area-inset-bottom))]',
				right: 'inset-y-0 right-0 h-full w-3/4 max-w-sm border-l px-4 pt-4 pb-5'
			}
		},
		defaultVariants: { side: 'bottom' }
	});
</script>

<script lang="ts">
	import { Dialog as SheetPrimitive } from 'bits-ui';
	import XIcon from '@lucide/svelte/icons/x';
	import type { Snippet } from 'svelte';
	import { cn, type WithoutChildrenOrChild } from '../../utils.js';
	import { buttonVariants } from '../button/index.js';

	let {
		ref = $bindable(null),
		class: className,
		side = 'bottom',
		closeLabel = 'Close',
		onInteractOutside,
		children,
		...restProps
	}: WithoutChildrenOrChild<SheetPrimitive.ContentProps> & {
		side?: SheetSide;
		closeLabel?: string;
		children: Snippet;
	} = $props();
</script>

<SheetPrimitive.Portal>
	<SheetPrimitive.Overlay data-slot="sheet-overlay" class="fixed inset-0 z-50 bg-overlay" />
	<SheetPrimitive.Content
		bind:ref
		data-slot="sheet-content"
		data-side={side}
		class={cn(sheetVariants({ side }), className)}
		onInteractOutside={(e) => {
			// A toast's action (Undo) is tapped over the open sheet: that must not close it.
			if (e.target instanceof Element && e.target.closest('[data-sonner-toast]'))
				e.preventDefault();
			onInteractOutside?.(e);
		}}
		{...restProps}
	>
		{#if side === 'bottom'}
			<div
				data-slot="sheet-handle"
				aria-hidden="true"
				class="mx-auto h-1 w-9 shrink-0 rounded-(--radius-pill) bg-border"
			></div>
		{/if}
		{@render children()}
		<SheetPrimitive.Close
			data-slot="sheet-close"
			class={cn(
				buttonVariants({ variant: 'ghost', size: 'icon' }),
				'absolute right-2 text-foreground',
				side === 'bottom' ? 'top-7' : 'top-4'
			)}
		>
			<XIcon aria-hidden="true" />
			<span class="sr-only">{closeLabel}</span>
		</SheetPrimitive.Close>
	</SheetPrimitive.Content>
</SheetPrimitive.Portal>
