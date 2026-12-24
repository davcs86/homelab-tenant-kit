<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '../../utils.js';

	// What stands where a list has nothing in it (COMPONENTS §5): one line, a muted one, and the action that fills it.
	let {
		title,
		description,
		class: className,
		children
	}: {
		title: string;
		description?: string;
		class?: string;
		/** The add action. */
		children?: Snippet;
	} = $props();
</script>

<div
	data-slot="empty-state"
	class={cn(
		'flex flex-col items-start gap-3 rounded-(--radius-card-section) border border-dashed bg-card p-5.5 text-card-foreground [&>[data-slot=button]]:max-w-full [&>[data-slot=button]]:text-center [&>[data-slot=button]]:whitespace-normal',
		className
	)}
>
	<p class="text-(length:--font-size-lead) leading-tight font-(--control-weight) wrap-anywhere">
		{title}
	</p>
	{#if description}
		<p class="text-(length:--font-size-secondary-sm) wrap-anywhere text-muted-foreground">
			{description}
		</p>
	{/if}
	{@render children?.()}
</div>
