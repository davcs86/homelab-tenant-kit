<script lang="ts">
	import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
	import type { HTMLSelectAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import { fieldClass } from '../input/field-class.js';

	// The browser's own select in the Input's box (COMPONENTS §2): one choice from a closed list, its options given
	// as content.
	let {
		ref = $bindable(null),
		value = $bindable(),
		class: className,
		children,
		...restProps
	}: WithElementRef<Omit<HTMLSelectAttributes, 'multiple' | 'size'>, HTMLSelectElement> = $props();
</script>

<div class="relative">
	<select
		bind:this={ref}
		data-slot="native-select"
		class={cn(fieldClass, 'peer h-(--control-height) appearance-none pr-9 pl-3', className)}
		bind:value
		{...restProps}
	>
		{@render children?.()}
	</select>
	<ChevronDownIcon
		aria-hidden="true"
		class="pointer-events-none absolute top-1/2 right-3 size-4 -translate-y-1/2 peer-disabled:opacity-50"
	/>
</div>
