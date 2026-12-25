<script lang="ts">
	import CheckIcon from '@lucide/svelte/icons/check';
	import MinusIcon from '@lucide/svelte/icons/minus';
	import type { Snippet } from 'svelte';
	import type { HTMLInputAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	// A native checkbox (COMPONENTS §3), so a page without JavaScript looks and posts the same. With `children` it
	// renders the whole 44 px row as a label, the label being part of the target; without, the bare 20 px box for a
	// row the caller draws. With `description` too, the box's name is its label alone, as a radio row's is.
	let {
		ref = $bindable(null),
		checked = $bindable(false),
		indeterminate = $bindable(false),
		class: className,
		description,
		children,
		...restProps
	}: WithElementRef<Omit<HTMLInputAttributes, 'type' | 'children'>, HTMLInputElement> & {
		/** One line under the label. */
		description?: string;
		children?: Snippet;
	} = $props();

	const uid = $props.id();
	const labelId = `${uid}-label`;
	const descriptionId = `${uid}-description`;
</script>

{#snippet box()}
	<span class="peer relative inline-grid size-5 shrink-0 place-items-center">
		<input
			bind:this={ref}
			type="checkbox"
			data-slot="checkbox"
			class={cn(
				'peer size-5 appearance-none rounded-(--radius-xs) border border-input bg-background checked:border-primary checked:bg-primary indeterminate:border-primary indeterminate:bg-primary disabled:cursor-not-allowed aria-invalid:border-destructive',
				!children && 'disabled:opacity-50',
				className
			)}
			bind:checked
			bind:indeterminate
			aria-labelledby={children && description ? labelId : undefined}
			aria-describedby={children && description ? descriptionId : undefined}
			{...restProps}
		/>
		<CheckIcon
			aria-hidden="true"
			class="pointer-events-none absolute hidden size-3.5 text-primary-foreground peer-checked:block peer-indeterminate:hidden"
		/>
		<MinusIcon
			aria-hidden="true"
			class="pointer-events-none absolute hidden size-3.5 text-primary-foreground peer-indeterminate:block"
		/>
	</span>
{/snippet}

{#if children}
	<!-- The words take the rest of the row, and go under the box where their longest word does not fit beside it. -->
	<label
		data-slot="checkbox-row"
		class="flex min-h-(--target-min) min-w-0 flex-wrap items-center gap-x-3 py-2 has-disabled:cursor-not-allowed has-disabled:opacity-50 has-aria-disabled:opacity-50"
	>
		{@render box()}
		{#if description}
			<span class="min-w-0 grow basis-[min-content] wrap-break-word">
				<span id={labelId} class="block">{@render children()}</span>
				<span
					id={descriptionId}
					class="block text-(length:--font-size-secondary-sm) text-muted-foreground"
				>
					{description}
				</span>
			</span>
		{:else}
			<span class="min-w-0 grow basis-[min-content] wrap-break-word">{@render children()}</span>
		{/if}
	</label>
{:else}
	{@render box()}
{/if}
