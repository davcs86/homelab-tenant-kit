<script lang="ts">
	import { untrack, type Snippet } from 'svelte';
	import { PAGE_BLOCK } from '../components/page/block.js';
	import { cn } from '../utils.js';
	import { isEmbed } from './drawer.js';
	import FormFailure from './FormFailure.svelte';
	import { registerForm } from './places.js';
	import { failedSave } from './save-failure.js';

	// A form page's frame: as a page, its title, header and back link (`chrome`), a failed save and the form; in a
	// FormSheet, the form alone, under the sheet's title and its alert. From 1280 px a form keeps to the left column of the block, unless it holds a
	// two-column grid: Page.Columns, or one of its own.
	// `answer` is the action's refusal: its `message`, about no field, is told as any failed save is, in the one alert.
	let {
		documentTitle,
		chrome,
		answer,
		class: className,
		children
	}: {
		documentTitle: string;
		chrome: Snippet;
		answer?: { message?: string } | null;
		class?: string;
		children: Snippet;
	} = $props();

	const embed = isEmbed();
	let failure = $state<ReturnType<typeof FormFailure>>();
	let scroller = $state<HTMLElement | null>(null);

	$effect(() => {
		if (embed) return;
		scroller = document.documentElement;
		return registerForm({ sheet: false, fail: (told) => failure?.show(told) });
	});

	// A frame that is itself a column with a gap keeps its own under the alert.
	const under = $derived(/\bgap-/.test(className ?? '') ? '' : 'mb-3.5');

	const first = untrack(() => answer);
	$effect(() => {
		if (!answer?.message || answer === first) return;
		const { message } = answer;
		// The alert is drawn at once, which an effect must not do.
		queueMicrotask(() => failedSave(message));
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
			"xl:[&:not(:has(form[class*='xl:grid-cols-'],form_[class*='xl:grid-cols-']))>[data-slot=form-failure]]:max-w-112",
			className
		)}
		onsubmitcapture={(event) => failure?.submitted(event)}
	>
		{@render chrome()}
		<FormFailure bind:this={failure} {scroller} first={first?.message} class={cn('top-0', under)} />
		{@render children()}
	</div>
{/if}
