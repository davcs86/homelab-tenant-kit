<script lang="ts">
	import { AlertDialog as AlertDialogPrimitive } from 'bits-ui';
	import { cn } from '../../utils.js';
	import { buttonVariants, type ButtonSize, type ButtonVariant } from '../button/index.js';

	let {
		ref = $bindable(null),
		class: className,
		variant = 'outline',
		size = 'default',
		type = 'button',
		...restProps
	}: AlertDialogPrimitive.CancelProps & { variant?: ButtonVariant; size?: ButtonSize } = $props();
</script>

<AlertDialogPrimitive.Cancel
	bind:ref
	data-slot="alert-dialog-cancel"
	{type}
	class={cn(buttonVariants({ variant, size }), className)}
	{...restProps}
/>
