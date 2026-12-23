<script lang="ts">
	import { AlertDialog as AlertDialogPrimitive } from 'bits-ui';
	import { cn, type WithoutChild } from '../../utils.js';
	import { DIALOG_BOX } from '../dialog/box.js';
	import { dropSecondTap } from './double-tap.js';

	let {
		ref = $bindable(null),
		class: className,
		onOpenAutoFocus,
		...restProps
	}: WithoutChild<AlertDialogPrimitive.ContentProps> = $props();

	// It opens on Cancel, the answer that changes nothing. In a window too short to show it with the question, it opens on
	// the title: the focus is in view, and the question is not scrolled away.
	function focusFirst(event: Event) {
		onOpenAutoFocus?.(event);
		const part = (name: string) =>
			ref?.querySelector<HTMLElement>(`[data-slot="alert-dialog-${name}"]`);
		const cancel = part('cancel');
		if (event.defaultPrevented || !ref || !cancel) return;
		event.preventDefault();
		const title = part('title');
		const below = cancel.getBoundingClientRect().bottom > ref.getBoundingClientRect().bottom;
		if (below && title) title.tabIndex = -1;
		(below && title ? title : cancel).focus({ preventScroll: true });
	}
</script>

<AlertDialogPrimitive.Portal>
	<AlertDialogPrimitive.Overlay
		data-slot="alert-dialog-overlay"
		class="fixed inset-0 z-60 bg-overlay"
	/>
	<AlertDialogPrimitive.Content
		bind:ref
		data-slot="alert-dialog-content"
		class={cn(DIALOG_BOX, 'z-60', className)}
		onOpenAutoFocus={focusFirst}
		{...restProps}
		onclickcapture={dropSecondTap}
	/>
</AlertDialogPrimitive.Portal>
