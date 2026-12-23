<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '../../utils.js';

	// A page's title line (DESIGN §3.3): an optional back link, h1 30/600 beside the actions, the
	// description under both, and on account pages a hairline.
	let {
		title,
		description,
		actions,
		back,
		rule = false,
		class: className
	}: {
		title: string;
		description?: string;
		actions?: Snippet;
		/** "‹ {label}": the "‹" is decorative, so the link's name is the label alone. */
		back?: { href: string; label: string };
		rule?: boolean;
		class?: string;
	} = $props();
</script>

<!-- The 18 px under it are its own margin: what follows adds no gap (Page takes the margin away and gives its own). -->
<header
	data-slot="page-header"
	class={cn('mb-4.5 flex flex-col', rule && 'border-b pb-4.5', className)}
>
	{#if back}
		<a
			href={back.href}
			class="mb-4 flex min-h-11 items-center gap-1 text-(length:--font-size-secondary) font-semibold text-primary-ink hover:underline"
		>
			<span aria-hidden="true">‹</span>{back.label}
		</a>
	{/if}
	<div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
		<h1 class="min-w-0 text-(length:--font-size-title) leading-tight font-heading wrap-anywhere">
			{title}
		</h1>
		{#if actions}
			<!-- At 200 % text a label wraps in its button. -->
			<div
				class="flex max-w-full flex-wrap items-center gap-2 *:max-w-full *:text-center *:whitespace-normal"
			>
				{@render actions()}
			</div>
		{/if}
	</div>
	{#if description}
		<p class="mt-1 text-sm wrap-anywhere text-muted-foreground">{description}</p>
	{/if}
</header>
