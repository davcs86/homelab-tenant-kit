<script lang="ts">
	import { Button, PageHeader } from '../../src/lib/index.js';

	let { title = 'Reports' }: { title?: string } = $props();
</script>

<PageHeader {title} description="Every report">
	{#snippet actions()}
		<Button>New report</Button>
	{/snippet}
</PageHeader>
