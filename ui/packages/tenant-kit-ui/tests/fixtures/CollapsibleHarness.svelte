<script lang="ts">
	import { Collapsible } from '../../src/lib/index.js';

	let open = $state(false);
</script>

<Collapsible.Root bind:open>
	<Collapsible.Trigger>Details</Collapsible.Trigger>
	<Collapsible.Content>The hidden part.</Collapsible.Content>
</Collapsible.Root>
<output>{open ? 'open' : 'closed'}</output>
