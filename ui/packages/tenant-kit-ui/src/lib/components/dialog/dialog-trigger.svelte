<script lang="ts">
	import { Dialog as DialogPrimitive } from 'bits-ui';

	// Its own button never sends the form it stands in; the app's (`child`) keeps the type it has.
	let { ref = $bindable(null), child, ...restProps }: DialogPrimitive.TriggerProps = $props();
	const plain = $derived(child ? {} : { type: 'button' as const });
</script>

<DialogPrimitive.Trigger bind:ref {child} {...plain} {...restProps} />
