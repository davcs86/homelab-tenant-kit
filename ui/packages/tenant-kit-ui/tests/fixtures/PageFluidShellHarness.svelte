<script lang="ts">
	import { AppShell } from '../../src/lib/index.js';
	import PageFluidHarness from './PageFluidHarness.svelte';
</script>

<AppShell appName="Reports" entries={[{ href: '/', label: 'Home' }]}>
	<PageFluidHarness />
</AppShell>
