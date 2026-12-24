<script lang="ts">
	import { Button, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
	import type { WriteTx } from '@hom3lab/tenant-kit-ui/offline';
	import { offline } from '../../../lib/offline/client.js';

	// Kit CI's overlay (testdata/overlays/README.md): writes that put nothing in the outbox.
	async function write(fn: (tx: WriteTx) => void) {
		const o = await offline();
		if (!('reason' in o)) await o.store.write(fn);
	}
</script>

<svelte:head><title>Drafts</title></svelte:head>

<Page.Root>
	<PageHeader title="Drafts" />
	<Page.Main>
		<Button onclick={() => write((tx) => tx.put('drafts', { id: 'a' }))}>Keep a draft</Button>
		<Button onclick={() => write((tx) => tx.delete('drafts', 'a'))}>Delete the draft</Button>
	</Page.Main>
</Page.Root>
