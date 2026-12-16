<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '../../utils.js';

	// A page's title line (DESIGN §3.3): an optional back link, h1 30/600, and on account pages a hairline under it.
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

<header
	data-slot="page-header"
	class={cn(
		'flex flex-wrap items-end justify-between gap-4 pb-6',
		rule && 'mb-6 border-b',
		className
	)}
>
	{#if back}
		<a
			href={back.href}
			class="flex min-h-11 basis-full items-center gap-1 text-(length:--font-size-secondary) font-semibold text-primary-ink hover:underline"
		>
			<span aria-hidden="true">‹</span>{back.label}
		</a>
	{/if}
	<div class="flex min-w-0 flex-col gap-1">
		<h1 class="text-(length:--font-size-title) leading-tight font-heading wrap-anywhere">
			{title}
		</h1>
		{#if description}
			<p class="text-sm text-muted-foreground">{description}</p>
		{/if}
	</div>
	{#if actions}
		<div class="flex flex-wrap gap-2">{@render actions()}</div>
	{/if}
</header>
