<script lang="ts">
	import { Button, Input, Label, Sheet, buttonVariants } from '../../src/lib/index.js';

	let { side }: { side?: 'bottom' | 'right' } = $props();
	let open = $state(false);
</script>

<Sheet.Root bind:open>
	<Sheet.Trigger class={buttonVariants()}>Add a note</Sheet.Trigger>
	<Sheet.Content {side}>
		<Sheet.Header>
			<Sheet.Title>New note</Sheet.Title>
			<Sheet.Description>Write it, then save.</Sheet.Description>
		</Sheet.Header>
		<Label for="note">Note</Label>
		<Input id="note" />
		<Sheet.Footer>
			<Button size="lg" onclick={() => (open = false)}>Save</Button>
			<Sheet.Close class={buttonVariants({ variant: 'outline', size: 'lg' })}>Cancel</Sheet.Close>
		</Sheet.Footer>
	</Sheet.Content>
</Sheet.Root>
