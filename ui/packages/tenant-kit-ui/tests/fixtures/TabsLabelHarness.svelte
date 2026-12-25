<script lang="ts">
	import { Card, Tabs } from '../../src/lib/index.js';

	const lists = [
		['Weight', 'Length', 'Head'],
		['Notifications', 'Other settings'],
		['Day', 'Week', 'Month', 'Year', 'All']
	];
</script>

<div class="px-4">
	<Card.Root>
		<Card.Content class="flex flex-col gap-3">
			{#each lists as names (names)}
				<Tabs.Root value={names[1]}>
					<Tabs.List aria-label={names.join(', ')}>
						{#each names as name (name)}<Tabs.Trigger value={name}>{name}</Tabs.Trigger>{/each}
					</Tabs.List>
				</Tabs.Root>
			{/each}
		</Card.Content>
	</Card.Root>
</div>
