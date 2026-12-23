<script lang="ts">
	import { AppShell } from '../../src/lib/index.js';
	import PageHarness from './PageHarness.svelte';
</script>

<AppShell appName="Reports" entries={[{ href: '/', label: 'Home' }]}>
	<PageHarness />
</AppShell>
