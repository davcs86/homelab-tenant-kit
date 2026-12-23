<script lang="ts">
	import { AlertDialog, Button, Sheet, buttonVariants } from '../../src/lib/index.js';

	// As the offline host and the shell stand in a page: the question comes before the sheet that asks it.
	let asking = $state(false);
</script>

<AlertDialog.Root bind:open={asking}>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Sign out with unsent changes?</AlertDialog.Title>
			<AlertDialog.Description>1 change has not been sent.</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Action>Sign out</AlertDialog.Action>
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
		<Button variant="outline" onclick={() => (asking = true)}>Leave</Button>
	</Sheet.Content>
</Sheet.Root>
