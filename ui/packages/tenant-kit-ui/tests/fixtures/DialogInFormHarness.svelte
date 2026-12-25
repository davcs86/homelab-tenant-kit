<script lang="ts">
	import { AlertDialog, Dialog, Sheet } from '../../src/lib/index.js';

	// A form around what opens the panel, and one in the panel around what closes it.
	let {
		kind,
		onsubmit
	}: { kind: 'dialog' | 'sheet' | 'alert dialog'; onsubmit: (form: string) => void } = $props();

	const send = (form: string) => (event: SubmitEvent) => {
		event.preventDefault();
		onsubmit(form);
	};
</script>

<form method="POST" onsubmit={send('around')}>
	{#if kind === 'dialog'}
		<Dialog.Root>
			<Dialog.Trigger>Open</Dialog.Trigger>
			<Dialog.Content>
				<Dialog.Title>Settings</Dialog.Title>
				<form method="POST" onsubmit={send('inside')}>
					<Dialog.Close>Leave</Dialog.Close>
					<Dialog.Close>
						{#snippet child({ props })}<button type="submit" {...props}>Send</button>{/snippet}
					</Dialog.Close>
				</form>
			</Dialog.Content>
		</Dialog.Root>
	{:else if kind === 'sheet'}
		<Sheet.Root>
			<Sheet.Trigger>Open</Sheet.Trigger>
			<Sheet.Content>
				<Sheet.Title>Settings</Sheet.Title>
				<form method="POST" onsubmit={send('inside')}><Sheet.Close>Leave</Sheet.Close></form>
			</Sheet.Content>
		</Sheet.Root>
	{:else}
		<AlertDialog.Root>
			<AlertDialog.Trigger>Open</AlertDialog.Trigger>
			<AlertDialog.Content>
				<AlertDialog.Title>Leave?</AlertDialog.Title>
				<form method="POST" onsubmit={send('inside')}>
					<AlertDialog.Cancel>Leave</AlertDialog.Cancel>
				</form>
			</AlertDialog.Content>
		</AlertDialog.Root>
	{/if}
</form>
