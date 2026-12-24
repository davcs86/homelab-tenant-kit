<script lang="ts">
	import { Button, PageHeader } from '../../src/lib/index.js';

	let {
		title = 'Reports',
		rule = false,
		after = false
	}: { title?: string; rule?: boolean; after?: boolean } = $props();
</script>

<PageHeader {title} {rule} description="Every report">
	{#snippet actions()}
		<Button>New report</Button>
	{/snippet}
</PageHeader>
{#if after}<p data-testid="after">What follows</p>{/if}
