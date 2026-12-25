<script lang="ts">
	import { Menu, Sheet } from '../../src/lib/index.js';

	let { inSheet = false, name }: { inSheet?: boolean; name?: string } = $props();

	const long = 'Donaudampfschifffahrtsgesellschaft';
</script>

{#snippet menu()}
	<Menu.Root>
		<Menu.Trigger label="Actions for {long}" />
		<Menu.Content aria-label={name}>
			<Menu.Item>Edit</Menu.Item>
			<Menu.Item>Move everything of {long} to another person</Menu.Item>
			<Menu.CheckboxItem checked>{long}{long}</Menu.CheckboxItem>
			<Menu.Separator />
			<Menu.Item destructive>Delete {long}</Menu.Item>
		</Menu.Content>
	</Menu.Root>
{/snippet}

{#if inSheet}
	<Sheet.Root>
		<Sheet.Trigger>Open the sheet</Sheet.Trigger>
		<Sheet.Content>
			<Sheet.Title>People</Sheet.Title>
			{@render menu()}
		</Sheet.Content>
	</Sheet.Root>
{:else}
	{@render menu()}
{/if}
