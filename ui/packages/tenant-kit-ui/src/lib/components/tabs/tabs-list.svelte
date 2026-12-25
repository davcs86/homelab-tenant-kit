<script lang="ts">
	import { Tabs as TabsPrimitive } from 'bits-ui';
	import { cn } from '../../utils.js';

	let { ref = $bindable(null), class: className, ...restProps }: TabsPrimitive.ListProps = $props();
</script>

<TabsPrimitive.List
	bind:ref
	data-slot="tabs-list"
	class={cn(
		'flex w-full flex-wrap items-center gap-1 rounded-(--radius-control) bg-muted p-1 text-muted-foreground',
		className
	)}
	{...restProps}
/>
