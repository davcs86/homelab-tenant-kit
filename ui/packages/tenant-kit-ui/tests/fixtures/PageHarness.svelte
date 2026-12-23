<script lang="ts">
	import { Page, PageHeader } from '../../src/lib/index.js';

	let { width }: { width?: 'list' | 'form' } = $props();
</script>

{#snippet box(id: string)}
	<div data-testid={id} class="h-10 border">{id}</div>
{/snippet}

<Page.Root {width} aria-busy="false">
	<PageHeader title="People" />
	{@render box('alert')}
	<Page.Main>
		{@render box('list')}
		{@render box('more')}
	</Page.Main>
	<Page.Aside>
		{@render box('note')}
	</Page.Aside>
</Page.Root>
