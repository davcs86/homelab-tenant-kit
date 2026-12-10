<script lang="ts">
	import { Toggle as TogglePrimitive } from 'bits-ui';
	import { cn } from '../../utils.js';
	import { toggleClass } from './variants.js';

	let {
		ref = $bindable(null),
		pressed = $bindable(false),
		class: className,
		...restProps
	}: TogglePrimitive.RootProps = $props();
</script>

<TogglePrimitive.Root
	bind:ref
	bind:pressed
	data-slot="toggle"
	class={cn(toggleClass, className)}
	{...restProps}
/>
