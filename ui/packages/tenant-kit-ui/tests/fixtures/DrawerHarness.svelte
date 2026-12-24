<script lang="ts">
	import { DrawerHost, Toaster, drawerRoutes } from '../../src/lib/index.js';

	let { href = '/users/new' }: { href?: string } = $props();

	const routes = drawerRoutes(import.meta.glob('./routes/**/+page.svelte'), './routes');
</script>

<a {href} data-drawer="Add user">Add user</a>
<DrawerHost {routes} />
<Toaster />
