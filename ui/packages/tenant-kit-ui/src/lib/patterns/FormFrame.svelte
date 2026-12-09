<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '../utils.js';
	import { isEmbed } from './drawer.js';

	// A form page's frame: as a page, its title, header and back link (`chrome`) and the form; in a FormSheet, the
	// form alone, under the sheet's title.
	let {
		documentTitle,
		chrome,
		class: className,
		children
	}: { documentTitle: string; chrome: Snippet; class?: string; children: Snippet } = $props();

	const embed = isEmbed();
</script>

<svelte:head>
	{#if !embed}<title>{documentTitle}</title>{/if}
</svelte:head>

{#if embed}
	<div data-slot="form-frame" class="flex flex-col gap-3.5">{@render children()}</div>
{:else}
	<div
		data-slot="form-frame"
		class={cn('w-full max-w-112 xl:mx-auto xl:w-230 xl:max-w-none', className)}
	>
		{@render chrome()}
		{@render children()}
	</div>
{/if}
