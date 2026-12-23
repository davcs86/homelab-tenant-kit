<script lang="ts">
	import { onMount } from 'svelte';
	import {
		AlertDialog,
		Button,
		Sheet,
		Toaster,
		buttonVariants,
		toast
	} from '../../src/lib/index.js';

	// As the offline host and the shell stand in a page: the question comes before the sheet that asks it.
	let { onanswer, inToast = false }: { onanswer?: () => void; inToast?: boolean } = $props();
	let asking = $state(false);

	const ask = () => (asking = true);
	// This toast stays after a tap, for the next one.
	const onClick = (event: MouseEvent) => {
		event.preventDefault();
		ask();
	};
	onMount(() => {
		if (inToast) toast('You can sign out here', { action: { label: 'Leave', onClick } });
	});
</script>

{#if inToast}<Toaster />{/if}

<AlertDialog.Root bind:open={asking}>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Sign out with unsent changes?</AlertDialog.Title>
			<AlertDialog.Description>1 change has not been sent.</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Action onclick={onanswer}>Sign out</AlertDialog.Action>
			<AlertDialog.Cancel>Stay</AlertDialog.Cancel>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>

<Sheet.Root>
	<Sheet.Trigger class={buttonVariants()}>More</Sheet.Trigger>
	<Sheet.Content>
		<Sheet.Header>
			<Sheet.Title>More</Sheet.Title>
			<Sheet.Description>Everything that is not a tab.</Sheet.Description>
		</Sheet.Header>
		<div class="h-80"></div>
		<Button variant="outline" onclick={ask}>Leave</Button>
	</Sheet.Content>
</Sheet.Root>
