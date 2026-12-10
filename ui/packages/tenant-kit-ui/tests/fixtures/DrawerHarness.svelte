<script lang="ts">
	import { DrawerHost, Toaster, drawerRoutes } from '../../src/lib/index.js';

	const routes = drawerRoutes(import.meta.glob('./routes/**/+page.svelte'), './routes');
</script>

<a href="/users/new" data-drawer="Add user">Add user</a>
<DrawerHost {routes} />
<Toaster />
