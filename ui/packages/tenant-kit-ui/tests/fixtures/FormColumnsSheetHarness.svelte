<script lang="ts">
	import { FormSheet } from '../../src/lib/index.js';
	import FormColumnsHarness from './FormColumnsHarness.svelte';
</script>

<FormSheet title="Add user" open onClose={() => {}}>
	<FormColumnsHarness />
</FormSheet>
