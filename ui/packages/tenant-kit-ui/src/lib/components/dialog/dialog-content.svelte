<script lang="ts">
	import { Dialog as DialogPrimitive } from 'bits-ui';
	import XIcon from '@lucide/svelte/icons/x';
	import type { Snippet } from 'svelte';
	import { cn, type WithoutChildrenOrChild } from '../../utils.js';
	import { buttonVariants } from '../button/index.js';
	import { DIALOG_BOX } from './box.js';

	let {
		ref = $bindable(null),
		class: className,
		closeLabel = 'Close',
		children,
		...restProps
	}: WithoutChildrenOrChild<DialogPrimitive.ContentProps> & {
		closeLabel?: string;
		children: Snippet;
	} = $props();
</script>

<DialogPrimitive.Portal>
	<DialogPrimitive.Overlay data-slot="dialog-overlay" class="fixed inset-0 z-50 bg-overlay" />
	<DialogPrimitive.Content
		bind:ref
		data-slot="dialog-content"
		class={cn(DIALOG_BOX, className)}
		{...restProps}
	>
		{@render children()}
		<DialogPrimitive.Close
			data-slot="dialog-close"
			class={cn(buttonVariants({ variant: 'ghost', size: 'icon' }), 'absolute top-1 right-1')}
		>
			<XIcon aria-hidden="true" />
			<span class="sr-only">{closeLabel}</span>
		</DialogPrimitive.Close>
	</DialogPrimitive.Content>
</DialogPrimitive.Portal>
