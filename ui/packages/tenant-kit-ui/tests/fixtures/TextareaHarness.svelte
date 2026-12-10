<script lang="ts">
	import { Label, Textarea } from '../../src/lib/index.js';

	let { invalid = false }: { invalid?: boolean } = $props();
	let value = $state('first');
</script>

<Label for="notes">Notes</Label>
<Textarea id="notes" bind:value aria-invalid={invalid ? 'true' : undefined} />
<output>{value}</output>
