<script lang="ts">
	import type { Snippet } from 'svelte';
	import { PAGE_BLOCK } from '../components/page/block.js';
	import { cn } from '../utils.js';
	import { isEmbed } from './drawer.js';
	import FailureAlert from './FailureAlert.svelte';
	import { registerForm, type FormPlace } from './save-failure.js';

	// A form page's frame: as a page, its title, header and back link (`chrome`), a failed save and the form; in a
	// FormSheet, the form alone, under the sheet's title and its alert. From 1280 px a form keeps to the left column of the block, unless it holds a
	// two-column grid: Page.Columns, or one of its own.
	let {
		documentTitle,
		chrome,
		class: className,
		children
	}: { documentTitle: string; chrome: Snippet; class?: string; children: Snippet } = $props();

	const embed = isEmbed();
	let failure = $state<Parameters<FormPlace['fail']>[0] | null>(null);

	$effect(() => {
		if (!embed) return registerForm({ sheet: false, fail: (told) => (failure = told) });
	});
</script>

<svelte:head>
	{#if !embed}<title>{documentTitle}</title>{/if}
</svelte:head>

{#if embed}
	<div data-slot="form-frame" class="flex flex-col gap-3.5">{@render children()}</div>
{:else}
	<div
		data-slot="form-frame"
		class={cn(
			'max-w-112',
			PAGE_BLOCK,
			"xl:[&_form:not([class*='xl:grid-cols-'],:has([class*='xl:grid-cols-']))]:max-w-112",
			className
		)}
		onsubmitcapture={() => (failure = null)}
	>
		{@render chrome()}
		{#if failure}<FailureAlert {failure} />{/if}
		{@render children()}
	</div>
{/if}
