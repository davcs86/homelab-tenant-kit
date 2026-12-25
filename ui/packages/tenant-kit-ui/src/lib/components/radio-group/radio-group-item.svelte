<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLInputAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';
	import { getRadioGroup } from './context.js';

	// The whole 60 px row is the label, so it is the target; the selected row takes the accent fill and a primary
	// border, and the radio its dot, so the state is never colour alone. The words wrap as a checkbox's do;
	// the padding at their sides does not grow with the text, which needs the room.
	let {
		ref = $bindable(null),
		value,
		description,
		disabled = false,
		class: className,
		children,
		...restProps
	}: WithElementRef<
		Omit<HTMLInputAttributes, 'type' | 'name' | 'value' | 'checked' | 'children'>,
		HTMLInputElement
	> & {
		value: string;
		/** One line under the label. */
		description?: string;
		disabled?: boolean;
		children: Snippet;
	} = $props();

	const group = getRadioGroup();
	const uid = $props.id();
	const labelId = `${uid}-label`;
	const descriptionId = `${uid}-description`;
</script>

<label
	data-slot="radio-group-item"
	class={cn(
		'flex min-h-15 min-w-0 cursor-pointer flex-wrap items-center gap-x-3 rounded-(--radius-control) border border-border bg-card px-[12px] py-2 has-checked:border-primary has-checked:bg-accent has-checked:text-accent-foreground has-disabled:cursor-not-allowed has-disabled:opacity-50',
		className
	)}
>
	<span class="relative inline-grid size-5 shrink-0 place-items-center">
		<input
			bind:this={ref}
			type="radio"
			name={group.name}
			{value}
			checked={group.value === value}
			disabled={disabled || group.disabled}
			aria-labelledby={labelId}
			aria-describedby={description ? descriptionId : undefined}
			class="peer size-5 appearance-none rounded-full border border-input bg-background checked:border-primary"
			onchange={() => group.select(value)}
			{...restProps}
		/>
		<span
			aria-hidden="true"
			class="pointer-events-none absolute hidden size-2.5 rounded-full bg-primary peer-checked:block"
		></span>
	</span>
	<span class="min-w-0 grow basis-[min-content] wrap-break-word">
		<!-- The radio's name is the label alone; the description describes it. -->
		<span id={labelId} class="block text-(length:--font-size-control) font-(--control-weight)">
			{@render children()}
		</span>
		{#if description}
			<span
				id={descriptionId}
				class="block text-(length:--font-size-secondary-sm) text-muted-foreground"
			>
				{description}
			</span>
		{/if}
	</span>
</label>
