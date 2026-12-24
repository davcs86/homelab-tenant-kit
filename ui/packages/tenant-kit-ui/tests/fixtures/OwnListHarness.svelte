<script lang="ts">
	import { DrawerHost, Toaster, drawerRoutes } from '../../src/lib/index.js';

	// A tenant's own list, whose host opens its own form pages beside the shell's, which opens the kit's: as the
	// add-screen skill shows.
	const shell = drawerRoutes(import.meta.glob('./routes/*/users/new/+page.svelte'), './routes');
	const own = drawerRoutes(import.meta.glob('./routes/*/items/**/+page.svelte'), './routes');
</script>

<h1>Items</h1>
<a href="/items/new" data-drawer="Add item">Add item</a>
<a href="/items/1/edit" data-drawer="Edit item">Edit item</a>
<DrawerHost routes={own} />
<DrawerHost routes={shell} />
<Toaster />
