<script lang="ts">
	import { DrawerHost, Toaster, drawerRoutes } from '../../src/lib/index.js';
	import NewUserPage from './routes/(app)/users/new/+page.svelte';

	const routes = drawerRoutes(import.meta.glob('./routes/**/+page.svelte'), './routes');
</script>

<!-- A form page with a link that opens another form in a sheet over it. -->
<NewUserPage data={{ team: 'Ops' }} />
<a href="/items/new" data-drawer="Add item">Add item</a>
<DrawerHost {routes} />
<Toaster />
