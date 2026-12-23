<script lang="ts">
	import type { SubmitFunction } from '$app/forms';
	import { enhance } from '$app/forms';
	import { goto, preloadData } from '$app/navigation';
	import { page } from '$app/state';
	import {
		Button,
		FormSheet,
		Toaster,
		closeDrawer,
		drawerClosed,
		loadAgain,
		once,
		toast
	} from '../../src/lib/index.js';

	// A tenant's own list with its own sheet, opened and closed as the add-screen skill shows.
	type Open = { title: string };
	const open = $derived((page.state as { items?: Open }).items);

	async function inSheet(e: MouseEvent, title: string) {
		const a = e.currentTarget as HTMLAnchorElement;
		e.preventDefault();
		await preloadData(a.pathname);
		const items: Open = { title };
		await drawerClosed();
		await goto(a.pathname, { state: { items } as App.PageState, shallow: true });
	}
	const saved: SubmitFunction = once(() => async () => {
		await closeDrawer();
		loadAgain();
		toast('Item added');
	});
</script>

<h1>Items</h1>
<a href="/items/new" onclick={(e) => inSheet(e, 'Add item')}>Add item</a>
<a href="/items/1/edit" onclick={(e) => inSheet(e, 'Edit item')}>Edit item</a>
{#if open}
	<FormSheet title={open.title} open onClose={closeDrawer}>
		<form method="POST" use:enhance={saved}><Button type="submit">{open.title}</Button></form>
	</FormSheet>
{/if}
<Toaster />
