<script lang="ts">
	import { DrawerHost, Toaster, drawerRoutes } from '../../src/lib/index.js';

	const routes = drawerRoutes(import.meta.glob('./routes/**/+page.svelte'), './routes');
</script>

<!-- A settings row's Edit link: the sheet opens on the row's own field. -->
<a href="/users/new" data-drawer="Add user" data-drawer-focus="note">Edit note</a>
<a href="/users/new" data-drawer="Add user">Add user</a>
<DrawerHost {routes} />
<Toaster />
