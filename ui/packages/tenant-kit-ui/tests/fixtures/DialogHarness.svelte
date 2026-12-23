<script lang="ts">
	import { Button, Dialog, buttonVariants } from '../../src/lib/index.js';

	let { title = 'Settings' }: { title?: string } = $props();
</script>

<Dialog.Root>
	<Dialog.Trigger class={buttonVariants()}>Open</Dialog.Trigger>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{title}</Dialog.Title>
			<Dialog.Description>Change your settings.</Dialog.Description>
		</Dialog.Header>
		<Dialog.Footer>
			<Button>Save</Button>
			<Dialog.Close class={buttonVariants({ variant: 'outline' })}>Cancel</Dialog.Close>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
