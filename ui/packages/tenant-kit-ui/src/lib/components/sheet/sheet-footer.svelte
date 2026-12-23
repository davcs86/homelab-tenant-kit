<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import { FormActions } from '../form-actions/index.js';

	let {
		ref = $bindable(null),
		class: className,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> = $props();
</script>

<FormActions bind:ref data-slot="sheet-footer" class={cn('mt-auto', className)} {...restProps} />
