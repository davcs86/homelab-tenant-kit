<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLFieldsetAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	// Field for a group of controls (COMPONENTS §3): the legend looks as a Label does, and the hint and the message
	// describe the group.
	let {
		ref = $bindable(null),
		legend,
		hint,
		error,
		id: givenId,
		'aria-describedby': describedby,
		class: className,
		children,
		...restProps
	}: WithElementRef<Omit<HTMLFieldsetAttributes, 'children'>, HTMLFieldSetElement> & {
		/** Names the group; shown above its controls. */
		legend: string;
		hint?: string;
		/** The group's refusal. A fieldset takes no focus: a FormErrorSummary names the first control instead. */
		error?: string;
		children: Snippet;
	} = $props();

	const uid = $props.id();
	const id = $derived(givenId ?? uid);
	const hintId = $derived(`${id}-hint`);
	const errorId = $derived(`${id}-error`);
</script>

<fieldset
	bind:this={ref}
	{id}
	data-slot="fieldset"
	aria-describedby={[describedby, hint && hintId, error && errorId].filter(Boolean).join(' ') ||
		undefined}
	class={cn('grid w-full min-w-0 grid-cols-1', className)}
	{...restProps}
>
	<legend
		class="mb-1.5 text-(length:--font-size-secondary-sm) leading-tight font-(--control-weight)"
	>
		{legend}
	</legend>
	{@render children()}
	{#if hint}
		<p id={hintId} class="mt-1.5 text-(length:--font-size-meta) text-muted-foreground">{hint}</p>
	{/if}
	<p
		id={errorId}
		aria-live="polite"
		class="mt-1.5 text-(length:--font-size-meta) font-(--control-weight) text-destructive empty:hidden"
	>
		{error ?? ''}
	</p>
</fieldset>
