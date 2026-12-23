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

	// It opens on Cancel, the answer that changes nothing; without scrolling the question out of a short window.
	function focusCancel(event: Event) {
		onOpenAutoFocus?.(event);
		const cancel = ref?.querySelector<HTMLElement>('[data-slot="alert-dialog-cancel"]');
		if (event.defaultPrevented || !cancel) return;
		event.preventDefault();
		cancel.focus({ preventScroll: true });
	}
</script>

<AlertDialogPrimitive.Portal>
	<AlertDialogPrimitive.Overlay
		data-slot="alert-dialog-overlay"
		class="fixed inset-0 z-50 bg-overlay"
	/>
	<AlertDialogPrimitive.Content
		bind:ref
		data-slot="alert-dialog-content"
		class={cn(DIALOG_BOX, className)}
		onOpenAutoFocus={focusCancel}
		{...restProps}
		onclickcapture={dropSecondTap}
	/>
</AlertDialogPrimitive.Portal>
