<script module lang="ts">
	let odd = false;

	/** The same address, spelled as it was not for the last sheet: with one or two empty parameters at its end. */
	function respelled(href: string): string {
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- the asked address, not page state
		const url = new URL(href, location.href);
		odd = !odd;
		url.search += odd ? '&' : '&&';
		return url.href;
	}
</script>

<script lang="ts">
	import { applyAction } from '$app/forms';
	import { goto, onNavigate, preloadData } from '$app/navigation';
	import { page, updated } from '$app/state';
	import { toast } from '../components/toaster/toast.js';
	import { SENTENCES } from '../sentences.js';
	import {
		closeDrawer,
		drawerOf,
		openOnce,
		registerDrawerHost,
		type DrawerRoutes,
		type DrawerState
	} from './drawer.js';
	import FormSheet from './FormSheet.svelte';
	import { resume } from './load-again.js';
	import { keepTyped } from './typed.js';

	// With JavaScript, a plain click on a link marked data-drawer="Title" opens its page in a FormSheet over this
	// one, on the field data-drawer-focus names, if any; Back or Close returns. Any other click, and every link without JavaScript, navigates to the page.
	// A list may have a host of its own for its form pages, beside the shell's: each opens only the pages in its routes.
	let { routes }: { routes: DrawerRoutes } = $props();

	const drawer = $derived(drawerOf(page.state));
	const load = $derived(drawer && routes.match(new URL(drawer.href, location.href).pathname));
	let trigger: HTMLElement | null = null;
	// The answer to a submission made before this sheet opened (page.form outlives the sheet that got it): the page
	// in the sheet starts without it, and gets each answer that comes after.
	let earlier = $state.raw<unknown>(null);

	function onclick(e: MouseEvent) {
		if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) {
			return;
		}
		const a = e.target instanceof Element ? e.target.closest('a[data-drawer]') : null;
		if (!(a instanceof HTMLAnchorElement) || a.target || a.hasAttribute('download')) return;
		if (a.origin !== location.origin || !routes.match(a.pathname)) return;
		if (a.pathname + a.search === page.url.pathname + page.url.search) return;
		e.preventDefault();
		void show(a, a.pathname + a.search + a.hash, a.dataset.drawer ?? '', a.dataset.drawerFocus);
	}

	const show = (link: HTMLElement | null, href: string, title: string, focus: string | undefined) =>
		openOnce(href, async (latest) => {
			const online = navigator.onLine;
			// SvelteKit gives its last answer again, however old, for an address spelled the same. An invalidation drops
			// it, but also runs a load that the page still has open. The server does not get the empty parameters.
			const result = await preloadData(respelled(href));
			// No answer, or none from a working server: the page stays. After a deploy its files are gone, so it is visited.
			const failed = result.type === 'error' && result.status >= 500 && !(await updated.check());
			if (!(await latest())) return;
			if (failed) {
				toast.failure(online ? SENTENCES.serverError : SENTENCES.offline, {
					retry: () => void show(link, href, title, focus)
				});
				return;
			}
			// A page that redirects or refuses (no access, gone) is visited instead.
			if (result.type !== 'loaded' || result.status !== 200) {
				await goto(href);
				return;
			}
			const state: DrawerState = { href, title, data: result.data };
			if (focus) state.focus = focus;
			trigger = link;
			earlier = page.form;
			await goto(href, { state: { drawer: state }, shallow: true });
		});

	// SvelteKit takes Back and Forward to a sheet's entry for a navigation and empties page.form, though the page under
	// the sheet stays: its refusal, and what is typed there, are put back.
	onNavigate((nav) => {
		const { form, status, url } = page;
		if (nav.type !== 'popstate' || !nav.shallow || !form) return;
		let done = () => {};
		void keepTyped(() => new Promise<void>((resolve) => (done = resolve)));
		return async () => {
			// As a failure, whatever it was: a success would move the focus out of the sheet.
			if (page.url.href === url.href && !page.form) {
				const location = url.pathname + url.search;
				await applyAction({ type: 'failure', status, data: form, location });
			}
			done();
		};
	});

	let open = false;
	$effect(() => {
		if (open === (drawer !== undefined)) return;
		open = !open;
		if (!open) resume();
	});

	// What openDrawer asks: this host opens the pages of its routes, and only those.
	$effect(() =>
		registerDrawerHost(async (from, href, title, focus) => {
			const url = new URL(href, location.href);
			if (url.origin !== location.origin || !routes.match(url.pathname)) return false;
			await show(from, url.pathname + url.search + url.hash, title, focus);
			return true;
		})
	);

	// Focus goes back to the link that opened the sheet, however it closed.
	$effect(() => {
		if (drawer || !trigger) return;
		trigger.focus();
		trigger = null;
	});
</script>

<svelte:window onclickcapture={onclick} />

{#if drawer && load}
	{#await load() then loaded}
		<FormSheet title={drawer.title} open onClose={closeDrawer} initialFocus={drawer.focus}>
			<loaded.default data={drawer.data} form={page.form === earlier ? null : page.form} />
		</FormSheet>
	{/await}
{/if}
