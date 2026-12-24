<script lang="ts">
	import { Card, Page, PageHeader } from '../../src/lib/index.js';
</script>

<Page.Root width="fluid">
	<PageHeader title="Desk" />
	<div data-testid="alert" class="h-10 border">alert</div>
	<Page.Grid>
		<Card.Root data-testid="chart" class="col-span-full">
			<Card.Content>chart</Card.Content>
		</Card.Root>
		{#each ['one', 'two', 'three', 'four'] as id (id)}
			<Card.Root data-testid={id}>
				<Card.Content>{id}</Card.Content>
			</Card.Root>
		{/each}
	</Page.Grid>
</Page.Root>
