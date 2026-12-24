<script lang="ts">
	import { page } from '$app/state';
	import { DrawerHost, Toaster, drawerRoutes } from '../../src/lib/index.js';
	import InPlaceForm from './InPlaceForm.svelte';
	import { late } from './late.svelte.js';
	import NewUserPage from './routes/(app)/users/new/+page.svelte';

	const routes = drawerRoutes(import.meta.glob('./routes/**/+page.svelte'), './routes');
</script>

<!-- A form page, the list a link leads to, or a page with a form in place; a sheet opens over any of them. -->
{#if late.at === 'form'}
	<NewUserPage data={{ team: 'Ops' }} />
{:else if late.at === 'own'}
	<InPlaceForm form={page.form as { name?: string } | null} />
{:else}
	<h1>Users</h1>
	<label>Filter <input name="filter" /></label>
{/if}
<a href="/items/new" data-drawer="Add item">Add item</a>
<a href="/users/new" data-drawer="Add user">Add user</a>
<DrawerHost {routes} />
<Toaster />
