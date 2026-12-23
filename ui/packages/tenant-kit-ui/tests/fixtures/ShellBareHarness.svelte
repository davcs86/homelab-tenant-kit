<script lang="ts">
	import { AppShell, type NavEntry } from '../../src/lib/index.js';

	let { entries, bare = false }: { entries: NavEntry[]; bare?: boolean } = $props();
</script>

<AppShell appName="Reports" {entries} {bare}>
	{#snippet actions()}<span>Online</span>{/snippet}
	<h1>Page body</h1>
	<input aria-label="Lap" />
</AppShell>
