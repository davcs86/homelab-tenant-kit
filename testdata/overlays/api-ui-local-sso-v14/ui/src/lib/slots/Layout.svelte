<script lang="ts">
	import type { Snippet } from 'svelte';
	import { AppShell, type DrawerRoutes, type NavEntry } from '@hom3lab/tenant-kit-ui';

	// Kit CI's overlay (testdata/overlays/README.md): the kit's shell, with a line naming the user it was handed.
	let {
		appName,
		entries,
		drawer,
		user,
		children
	}: {
		appName: string;
		entries: NavEntry[];
		drawer?: DrawerRoutes;
		user: { username: string; roles: string[] };
		children: Snippet;
	} = $props();
</script>

<AppShell {appName} {entries} {drawer}>
	<p data-testid="tenant-layout" class="text-sm wrap-anywhere text-muted-foreground">Tenant layout for {user.username}</p>
	{@render children()}
</AppShell>
