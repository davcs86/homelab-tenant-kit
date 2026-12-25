<script lang="ts">
	import { AlertDialog as AlertDialogPrimitive } from 'bits-ui';

	// Its own button never sends the form it stands in; the app's (`child`) keeps the type it has.
	let { ref = $bindable(null), child, ...restProps }: AlertDialogPrimitive.TriggerProps = $props();
	const plain = $derived(child ? {} : { type: 'button' as const });
</script>

<AlertDialogPrimitive.Trigger bind:ref {child} {...plain} {...restProps} />
