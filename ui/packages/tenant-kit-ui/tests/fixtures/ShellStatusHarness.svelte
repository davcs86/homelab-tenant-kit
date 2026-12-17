<script lang="ts">
	import { AppShell, SyncStatus, type NavEntry } from '../../src/lib/index.js';
	import type { OutboxStatus } from '../../src/lib/offline/index.js';

	let { appName, entries, status }: { appName: string; entries: NavEntry[]; status: OutboxStatus } =
		$props();
</script>

<AppShell {appName} {entries}>
	{#snippet actions()}
		<SyncStatus {status} href="/offline/sync" />
	{/snippet}
	<h1>Page body</h1>
</AppShell>
