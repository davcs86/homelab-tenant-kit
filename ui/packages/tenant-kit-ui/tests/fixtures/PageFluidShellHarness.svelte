<script lang="ts">
	import { AppShell } from '../../src/lib/index.js';
	import PageFluidHarness from './PageFluidHarness.svelte';
</script>

<AppShell appName="Reports" entries={[{ href: '/', label: 'Home' }]}>
	{#snippet actions()}<a href="/status">Status</a>{/snippet}
	<PageFluidHarness />
</AppShell>
