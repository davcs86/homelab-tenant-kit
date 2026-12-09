<script lang="ts">
	import { ToggleGroup as ToggleGroupPrimitive } from 'bits-ui';
	import { cn } from '../../utils.js';

	// Filters and multi-select: type="multiple" gives each chip aria-pressed. Without JavaScript, write each chip as a
	// label around a visible checkbox in a GET form instead.
	let {
		ref = $bindable(null),
		value = $bindable(),
		class: className,
		...restProps
	}: ToggleGroupPrimitive.RootProps = $props();
</script>

<!-- bits-ui's root props are a union on `type`; binding `value` needs the cast. -->
<ToggleGroupPrimitive.Root
	bind:ref
	bind:value={value as never}
	data-slot="toggle-group"
	class={cn('flex flex-wrap items-center gap-2', className)}
	{...restProps}
/>
