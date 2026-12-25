<script lang="ts">
	import { AppShell, drawerRoutes, type NavEntry } from '../../src/lib/index.js';

	let { entries, onSignOut }: { entries: NavEntry[]; onSignOut?: () => void | Promise<void> } =
		$props();

	const drawer = drawerRoutes(import.meta.glob('./routes/**/+page.svelte'), './routes');
</script>

<AppShell appName="Reports" {entries} {drawer} {onSignOut}>
	<h1>Page body</h1>
	<a href="/users/new" data-drawer="Add user">Add user</a>
</AppShell>
