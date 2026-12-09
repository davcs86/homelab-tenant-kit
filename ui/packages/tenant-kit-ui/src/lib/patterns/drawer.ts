import { getContext, setContext, type Component } from 'svelte';
import type { SubmitFunction } from '$app/forms';
import { refreshAll } from '$app/navigation';
import { page } from '$app/state';
import { toast } from 'svelte-sonner';

/** An open sheet's `page.state.drawer`: the form page's href, the sheet's title and the page's loaded data. */
export type DrawerState = { href: string; title: string; data: Record<string, unknown> };

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- each page declares its own data and form props
export type DrawerLoader = () => Promise<{ default: Component<any> }>;

/** The form pages that may open in a sheet, matched by pathname. */
export type DrawerRoutes = { match(pathname: string): DrawerLoader | undefined };

const PAGE = '/+page.svelte';
const PARAM = /^\[\w+\]$/;

/**
 * Turns `import.meta.glob('/src/routes/**\/+page.svelte')` into the pages a `data-drawer` link may open. A
 * `[param]` segment matches one path segment and a `(group)` directory none; a route with a rest parameter, an
 * optional parameter or a matcher is refused here, by name, since only SvelteKit's router can match it.
 */
export function drawerRoutes(
	pages: Record<string, () => Promise<unknown>>,
	base: string = '/src/routes'
): DrawerRoutes {
	const routes = Object.entries(pages).map(([id, glob]) => {
		const load = glob as DrawerLoader;
		if (!id.startsWith(`${base}/`) || !id.endsWith(PAGE)) {
			throw new Error(`drawerRoutes: ${id} is not a +page.svelte under ${base}`);
		}
		const segments = id
			.slice(base.length, -PAGE.length)
			.split('/')
			.filter((s) => s !== '' && !/^\(.+\)$/.test(s));
		const bad = segments.find((s) => /[[\]]/.test(s) && !PARAM.test(s));
		if (bad !== undefined) {
			throw new Error(
				`drawerRoutes: ${id}: ${bad} cannot open in a sheet; only [param] segments can (no rest parameters, optional parameters or matchers)`
			);
		}
		const pattern = segments
			.map((s) => (PARAM.test(s) ? '[^/]+' : s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
			.join('/');
		return { segments, re: new RegExp(`^/${pattern}$`), load };
	});
	// As SvelteKit does, a fixed segment wins over a parameter in the same place: /users/new before /users/[id].
	routes.sort((a, b) => {
		for (let i = 0; i < Math.min(a.segments.length, b.segments.length); i++) {
			const diff = Number(PARAM.test(a.segments[i])) - Number(PARAM.test(b.segments[i]));
			if (diff !== 0) return diff;
		}
		return 0;
	});
	return { match: (pathname) => routes.find((r) => r.re.test(pathname))?.load };
}

/** The open sheet, if any, in a page's shallow-routing state. */
export function drawerOf(state: unknown): DrawerState | undefined {
	return (state as { drawer?: DrawerState } | undefined)?.drawer;
}

const EMBED = Symbol('tenant-kit-ui embed');

/** Called by FormSheet: the page rendered inside it is in embed mode. */
export function provideEmbed(): void {
	setContext(EMBED, true);
}

/** True inside a FormSheet: the page hides its own header, back link and title. */
export function isEmbed(): boolean {
	return getContext<boolean | undefined>(EMBED) === true;
}

/** Closes the open sheet: Back, so the history entry it pushed goes with it. */
export function closeDrawer(): void {
	history.back();
}

type OpenSheet = { fail(reason: string): void };
let openSheet: OpenSheet | null = null;

/** Called by an open FormSheet, so `failedSave` reaches it; the returned function lets go. */
export function registerSheet(sheet: OpenSheet): () => void {
	openSheet = sheet;
	return () => {
		if (openSheet === sheet) openSheet = null;
	};
}

const COULD_NOT_SAVE = "Couldn't save.";
// The design system's fixed sentences for a write that did not happen (DESIGN §8).
const OFFLINE = "No connection, so this wasn't saved. Try again when you're back online.";
const SERVER_ERROR =
	"Something went wrong on our side and this wasn't saved. Try again in a moment.";

/**
 * A save that did not happen: an open sheet stays open with every value and an alert, "Couldn't save." and the
 * reason; with no sheet open, a toast says it.
 */
export function failedSave(reason: string): void {
	if (openSheet) {
		openSheet.fail(reason);
		return;
	}
	toast.dismiss();
	toast(`${COULD_NOT_SAVE} ${reason}`);
}

async function closeAndWait(): Promise<void> {
	closeDrawer();
	for (let i = 0; i < 100 && drawerOf(page.state); i++) {
		await new Promise((r) => setTimeout(r, 20));
	}
}

/**
 * The submit function (`use:enhance={savedAs('User added')}`) of a form page that may open in a sheet. In a sheet,
 * a saved result closes it, refreshes the page under it and toasts `message`; a refusal stays in the sheet with
 * the page's answer; a failure keeps the sheet and its values (`failedSave`). Without a sheet the result is
 * applied as SvelteKit's own `enhance` applies it.
 */
export function savedAs(message: string): SubmitFunction {
	return () =>
		async ({ result, update }) => {
			if (result.type === 'error') {
				failedSave(result.status === undefined && !navigator.onLine ? OFFLINE : SERVER_ERROR);
				return;
			}
			if (!drawerOf(page.state) || result.type === 'failure') {
				await update({ reset: false });
				return;
			}
			await closeAndWait();
			await refreshAll();
			toast.dismiss();
			toast(message);
		};
}
