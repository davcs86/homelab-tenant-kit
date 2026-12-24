<script lang="ts">
	import CheckIcon from '@lucide/svelte/icons/check';
	import MinusIcon from '@lucide/svelte/icons/minus';
	import type { Snippet } from 'svelte';
	import type { HTMLInputAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	// A native checkbox (COMPONENTS §3), so a page without JavaScript looks and posts the same. With `children` it
	// renders the whole 44 px row as a label, the label being part of the target; without, the bare 20 px box for a
	// row the caller draws.
	let {
		ref = $bindable(null),
		checked = $bindable(false),
		indeterminate = $bindable(false),
		class: className,
		children,
		...restProps
	}: WithElementRef<Omit<HTMLInputAttributes, 'type' | 'children'>, HTMLInputElement> & {
		children?: Snippet;
	} = $props();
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
	<label
		data-slot="checkbox-row"
		class="flex min-h-(--target-min) items-center gap-3 has-disabled:cursor-not-allowed has-disabled:opacity-50 has-aria-disabled:opacity-50"
	>
		{@render box()}
		<span class="min-w-0 wrap-anywhere">{@render children()}</span>
	</label>
{:else}
	{@render box()}
{/if}
