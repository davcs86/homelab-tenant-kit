<script lang="ts">
	import { Button, Input, Label, Sheet, buttonVariants } from '../../src/lib/index.js';

	let {
		side,
		title = 'New note',
		description = 'Write it, then save.'
	}: { side?: 'bottom' | 'right'; title?: string; description?: string } = $props();
	let open = $state(false);
</script>

<Sheet.Root bind:open>
	<Sheet.Trigger class={buttonVariants()}>Add a note</Sheet.Trigger>
	<Sheet.Content {side}>
		<Sheet.Header>
			<Sheet.Title>{title}</Sheet.Title>
			{#if description}<Sheet.Description>{description}</Sheet.Description>{/if}
		</Sheet.Header>
		<Label for="note">Note</Label>
		<Input id="note" />
		<Sheet.Footer>
			<Button size="lg" onclick={() => (open = false)}>Save</Button>
			<Sheet.Close class={buttonVariants({ variant: 'outline', size: 'lg' })}>Cancel</Sheet.Close>
		</Sheet.Footer>
	</Sheet.Content>
</Sheet.Root>
