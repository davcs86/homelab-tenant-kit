<script lang="ts">
	import type { Snippet } from 'svelte';
	import * as Sheet from '../components/sheet/index.js';
	import { provideEmbed } from './drawer.js';
	import FormFailure from './FormFailure.svelte';
	import { loadAgain } from './load-again.js';
	import { registerForm, type FormPlace } from './places.js';

	// A form page in a bottom sheet (DESIGN §4.1): the page inside renders in embed mode, and a failed save shows
	// here, above the page, with every value kept.
	// initialFocus names the field it opens on (its name attribute), such as the one an Edit link came from; unset, or
	// naming no field, the sheet focuses as a dialog does.
	let {
		title,
		open,
		onClose,
		initialFocus,
		children
	}: {
		title: string;
		open: boolean;
		onClose: () => void;
		initialFocus?: string;
		children: Snippet;
	} = $props();

	let content = $state<HTMLElement | null>(null);

	function focusField(event: Event) {
		if (!initialFocus || !content) return;
		const field = content.querySelector(`[name="${CSS.escape(initialFocus)}"]`);
		if (!(field instanceof HTMLElement)) return;
		event.preventDefault();
		field.focus();
	}

	let failure = $state<ReturnType<typeof FormFailure>>();

	provideEmbed();

	$effect(() => {
		if (!open) return;
		const place: FormPlace = { sheet: true, fail: (told) => failure?.show(told) };
		const letGo = registerForm(place);
		return () => {
			letGo();
			// The list under the sheet shows what is stored after a save that got no answer.
			if (place.unanswered) loadAgain();
		};
	});
</script>

<Sheet.Root
	{open}
	onOpenChange={(next) => {
		if (!next) onClose();
	}}
>
	<!-- A new submit clears the failure of the last one, whoever answers it: a refusal of the page, or the server. -->
	<Sheet.Content
		bind:ref={content}
		onOpenAutoFocus={focusField}
		onsubmitcapture={(event: SubmitEvent) => failure?.submitted(event)}
	>
		<Sheet.Header>
			<Sheet.Title>{title}</Sheet.Title>
			<Sheet.Description class="sr-only">Fill in the form, then save.</Sheet.Description>
		</Sheet.Header>
		<!-- -top-2.5: the sheet's own padding, or the form shows in a gap above the alert. -->
		<FormFailure bind:this={failure} scroller={content} class="-top-2.5" />
		{@render children()}
	</Sheet.Content>
</Sheet.Root>
