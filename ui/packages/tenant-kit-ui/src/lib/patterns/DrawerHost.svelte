<script lang="ts">
	import { goto, preloadData } from '$app/navigation';
	import { page } from '$app/state';
	import { closeDrawer, drawerOf, type DrawerRoutes, type DrawerState } from './drawer.js';
	import FormSheet from './FormSheet.svelte';

	// With JavaScript, a plain click on a link marked data-drawer="Title" opens its page in a FormSheet over this
	// one, on the field data-drawer-focus names, if any; Back or Close returns. Any other click, and every link without JavaScript, navigates to the page.
	let { routes }: { routes: DrawerRoutes } = $props();

	const drawer = $derived(drawerOf(page.state));
	const pathname = (href: string) => new URL(href, location.href).pathname;
	let trigger: HTMLElement | null = null;
	// The answer to a submission made before this sheet opened (page.form outlives the sheet that got it): the page
	// in the sheet starts without it, and gets each answer that comes after.
	let earlier = $state.raw<unknown>(null);

	async function onclick(e: MouseEvent) {
		if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) {
			return;
		}
		const a = e.target instanceof Element ? e.target.closest('a[data-drawer]') : null;
		if (!(a instanceof HTMLAnchorElement) || a.target || a.hasAttribute('download')) return;
		if (a.origin !== location.origin || !routes.match(a.pathname)) return;
		if (a.pathname + a.search === page.url.pathname + page.url.search) return;
		e.preventDefault();
		trigger = a;
		const href = a.pathname + a.search + a.hash;
		const result = await preloadData(href);
		// A page that redirects or fails to load (no access, say) is visited instead.
		if (result.type !== 'loaded' || result.status !== 200) {
			await goto(href);
			return;
		}
		const state: DrawerState = { href, title: a.dataset.drawer ?? '', data: result.data };
		if (a.dataset.drawerFocus) state.focus = a.dataset.drawerFocus;
		earlier = page.form;
		await goto(href, { state: { drawer: state }, shallow: true });
	}

	// Focus goes back to the link that opened the sheet, however it closed.
	$effect(() => {
		if (drawer || !trigger) return;
		trigger.focus();
		trigger = null;
	});
</script>

<svelte:window onclickcapture={onclick} />

{#if drawer}
	{#await routes.match(pathname(drawer.href))?.() then loaded}
		<FormSheet title={drawer.title} open onClose={closeDrawer} initialFocus={drawer.focus}>
			{#if loaded}<loaded.default
					data={drawer.data}
					form={page.form === earlier ? null : page.form}
				/>{/if}
		</FormSheet>
	{/await}
{/if}
