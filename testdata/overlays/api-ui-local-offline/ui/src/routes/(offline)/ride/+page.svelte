<script lang="ts" module>
	// The ride lives in the page, as a running activity does: it goes on while the person reads the sync sheet.
	let release: (() => void) | undefined;
</script>

<script lang="ts">
	import { onMount } from 'svelte';
	import { Button, PageHeader } from '@hom3lab/tenant-kit-ui';
	import { hold } from '../../../lib/offline/client.js';

	const start = (sentence?: string) => (release ??= hold(sentence));
	// The test starts one while the sync sheet's page is shown.
	onMount(() => void Object.assign(window, { start }));

	function stop() {
		release?.();
		release = undefined;
	}
</script>

<PageHeader title="Ride" />
<Button onclick={() => start('An update is ready. Finish your ride first.')}>Start ride</Button>
<Button onclick={() => start()}>Start something</Button>
<Button onclick={stop}>Stop</Button>
