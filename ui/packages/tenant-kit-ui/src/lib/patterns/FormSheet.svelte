<script lang="ts">
	import type { Snippet } from 'svelte';
	import * as Alert from '../components/alert/index.js';
	import * as Sheet from '../components/sheet/index.js';
	import { provideEmbed, registerSheet } from './drawer.js';

	// A form page in a bottom sheet (DESIGN §4.1): the page inside renders in embed mode, and a failed save shows
	// here, above the page, with every value kept.
	let {
		title,
		open,
		onClose,
		children
	}: { title: string; open: boolean; onClose: () => void; children: Snippet } = $props();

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
	<Sheet.Content>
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
