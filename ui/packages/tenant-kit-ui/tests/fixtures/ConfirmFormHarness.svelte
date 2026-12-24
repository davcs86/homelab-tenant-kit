<script lang="ts">
	import { AlertDialog, buttonVariants } from '../../src/lib/index.js';

	let { onsubmit }: { onsubmit: () => void } = $props();
</script>

<AlertDialog.Root>
	<AlertDialog.Trigger class={buttonVariants({ variant: 'outline' })}>Remove</AlertDialog.Trigger>
	<AlertDialog.Content>
		<AlertDialog.Title>Remove this person?</AlertDialog.Title>
		<form
			method="POST"
			onsubmit={(event) => {
				event.preventDefault();
				onsubmit();
			}}
		>
			<AlertDialog.Footer>
				<AlertDialog.Action type="submit" variant="destructive">Remove person</AlertDialog.Action>
				<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			</AlertDialog.Footer>
		</form>
	</AlertDialog.Content>
</AlertDialog.Root>
