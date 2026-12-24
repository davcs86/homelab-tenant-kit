<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import type { WithElementRef } from '../../utils.js';
	import { FormActions } from '../form-actions/index.js';

	let { ref = $bindable(null), ...restProps }: WithElementRef<HTMLAttributes<HTMLDivElement>> =
		$props();
</script>

<FormActions bind:ref data-slot="alert-dialog-footer" {...restProps} />
