<script lang="ts">
	import { AlertDialog, buttonVariants } from '../../src/lib/index.js';

	let {
		onconfirm,
		confirm = 'Revoke token',
		title = 'Revoke this token?'
	}: { onconfirm?: () => void; confirm?: string; title?: string } = $props();
</script>

<AlertDialog.Root>
	<AlertDialog.Trigger class={buttonVariants({ variant: 'outline' })}>Revoke</AlertDialog.Trigger>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>{title}</AlertDialog.Title>
			<AlertDialog.Description>Anything using it stops working.</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Action variant="destructive" onclick={onconfirm}>
				{confirm}
			</AlertDialog.Action>
			<AlertDialog.Cancel>Keep it</AlertDialog.Cancel>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
