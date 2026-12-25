<script lang="ts">
	import { Tabs as TabsPrimitive } from 'bits-ui';
	import { cn } from '../../utils.js';

	let {
		ref = $bindable(null),
		class: className,
		...restProps
	}: TabsPrimitive.TriggerProps = $props();
</script>

<!-- Equal parts of the row, but never narrower than the longest word and 4 px beside it: then the list wraps. -->
<TabsPrimitive.Trigger
	bind:ref
	data-slot="tabs-trigger"
	class={cn(
		'inline-flex min-h-(--target-min) min-w-min flex-1 items-center justify-center rounded-(--radius-compact) px-[4px] text-(length:--font-size-secondary) font-(--control-weight) text-muted-foreground disabled:pointer-events-none disabled:opacity-50 data-[state=active]:bg-card data-[state=active]:text-card-foreground data-[state=active]:shadow-sm',
		className
	)}
	{...restProps}
/>
