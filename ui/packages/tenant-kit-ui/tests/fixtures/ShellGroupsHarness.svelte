<script lang="ts">
	import { AppShell, type NavEntry } from '../../src/lib/index.js';

	let { entries }: { entries: NavEntry[] } = $props();
</script>

<AppShell appName="Reports" {entries}>
	<h1>Page body</h1>
</AppShell>
