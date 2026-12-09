<script lang="ts">
	import { Label, Switch } from '../../src/lib/index.js';

	let checked = $state(false);
</script>

<div class="flex items-center gap-3">
	<Switch id="module" bind:checked />
	<Label for="module">Reports</Label>
	<span>{checked ? 'On' : 'Off'}</span>
</div>
