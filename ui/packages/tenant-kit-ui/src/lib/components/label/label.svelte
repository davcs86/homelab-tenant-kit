<script lang="ts">
	import { Label as LabelPrimitive } from 'bits-ui';
	import { cn } from '../../utils.js';

	let {
		ref = $bindable(null),
		class: className,
		...restProps
	}: LabelPrimitive.RootProps = $props();
</script>

<LabelPrimitive.Root
	bind:ref
	data-slot="label"
	class={cn(
		'flex items-center gap-2 text-(length:--font-size-secondary-sm) leading-tight font-(--control-weight) select-none peer-disabled:cursor-not-allowed peer-disabled:opacity-50 peer-has-disabled:cursor-not-allowed peer-has-disabled:opacity-50',
		className
	)}
	{...restProps}
/>
