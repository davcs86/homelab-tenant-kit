<script lang="ts">
	import { DrawerHost, Toaster, drawerRoutes } from '../../src/lib/index.js';

	const routes = drawerRoutes(import.meta.glob('./routes/**/+page.svelte'), './routes');
</script>

<a href="/items/new" data-drawer="Add item">Add item</a>
<DrawerHost {routes} />
<Toaster />
