<script lang="ts">
	import { Button, PageHeader, Table } from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../lib/app.js';

	// What the API holds. Add item is an (offline) page, rendered on the device: it opens as a page, not in a sheet.
	let { data } = $props();
</script>

<svelte:head><title>Items · {appName}</title></svelte:head>

<div class="flex max-w-180 flex-col gap-4">
	<PageHeader title="Items">
		{#snippet actions()}
			<Button href="/items/new">Add item</Button>
		{/snippet}
	</PageHeader>
	{#if data.items.length === 0}
		<p class="text-muted-foreground">No items yet.</p>
	{:else}
		<Table.Root label="Items">
			<Table.Header>
				<Table.Row><Table.Head>Title</Table.Head></Table.Row>
			</Table.Header>
			<Table.Body>
				{#each data.items as item (item.id)}
					<Table.Row><Table.Cell>{item.title}</Table.Cell></Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	{/if}
</div>
