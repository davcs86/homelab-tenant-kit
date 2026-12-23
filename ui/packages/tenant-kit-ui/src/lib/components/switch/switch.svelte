<script lang="ts">
	import { Switch as SwitchPrimitive } from 'bits-ui';
	import { cn, type WithoutChildrenOrChild } from '../../utils.js';

	// A 44 x 44 target around the 24 px track. Show the state in words beside it ("On", "Off"): never the switch
	// alone. Without JavaScript, use a checkbox in a form instead.
	let {
		ref = $bindable(null),
		checked = $bindable(false),
		class: className,
		...restProps
	}: WithoutChildrenOrChild<SwitchPrimitive.RootProps> = $props();
</script>

<SwitchPrimitive.Root
	bind:ref
	bind:checked
	data-slot="switch"
	class={cn(
		'peer group/switch inline-flex size-(--target-min) shrink-0 items-center justify-center rounded-(--radius-pill) disabled:cursor-not-allowed disabled:opacity-50',
		className
	)}
	{...restProps}
>
	<span
		class="flex h-6 w-11 items-center rounded-(--radius-pill) border border-input bg-muted group-data-[state=checked]/switch:border-primary group-data-[state=checked]/switch:bg-primary"
	>
		<SwitchPrimitive.Thumb
			data-slot="switch-thumb"
			class="pointer-events-none block size-4 translate-x-0.5 rounded-full bg-input data-[state=checked]:translate-x-6 data-[state=checked]:bg-primary-foreground motion-safe:transition-transform"
		/>
	</span>
</SwitchPrimitive.Root>
