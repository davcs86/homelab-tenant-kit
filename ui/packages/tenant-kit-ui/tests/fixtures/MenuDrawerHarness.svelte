<script lang="ts">
	import { AppShell, Menu, drawerRoutes, openDrawer } from '../../src/lib/index.js';

	const drawer = drawerRoutes(import.meta.glob('./routes/**/+page.svelte'), './routes');
	let trigger = $state<HTMLElement | null>(null);
</script>

<AppShell appName="Reports" entries={[{ href: '/', label: 'Home' }]} {drawer}>
	<h1>Users</h1>
	<Menu.Root>
		<Menu.Trigger bind:ref={trigger} label="Actions for users" />
		<Menu.Content>
			<Menu.Item onSelect={() => openDrawer('/users/new', 'Add user', { from: trigger })}>
				Add user
			</Menu.Item>
			<Menu.Item onSelect={() => openDrawer('/elsewhere', 'Elsewhere', { from: trigger })}>
				Elsewhere
			</Menu.Item>
		</Menu.Content>
	</Menu.Root>
</AppShell>
