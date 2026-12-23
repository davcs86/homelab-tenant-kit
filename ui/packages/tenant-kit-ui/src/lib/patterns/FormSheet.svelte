<script lang="ts">
	import type { Snippet } from 'svelte';
	import * as Alert from '../components/alert/index.js';
	import * as Sheet from '../components/sheet/index.js';
	import { provideEmbed, registerSheet } from './drawer.js';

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

	let failure = $state<string | null>(null);

	provideEmbed();

	$effect(() => {
		if (!open) return;
		failure = null;
		return registerSheet({ fail: (reason) => (failure = reason) });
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
		onsubmitcapture={() => (failure = null)}
	>
		<Sheet.Header>
			<Sheet.Title>{title}</Sheet.Title>
			<Sheet.Description class="sr-only">Fill in the form, then save.</Sheet.Description>
		</Sheet.Header>
		{#if failure}
			<Alert.Root variant="destructive">
				<Alert.Description><strong>Couldn't save.</strong> {failure}</Alert.Description>
			</Alert.Root>
		{/if}
		{@render children()}
	</Sheet.Content>
</Sheet.Root>
