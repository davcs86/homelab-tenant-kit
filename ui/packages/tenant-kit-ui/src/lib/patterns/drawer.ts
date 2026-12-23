import { getContext, setContext, type Component } from 'svelte';
import type { SubmitFunction } from '$app/forms';
import { goto, refreshAll } from '$app/navigation';
import { page } from '$app/state';
import { toast } from '../components/toaster/toast.js';
import { once } from './once.js';

/**
 * An open sheet's `page.state.drawer`: the form page's href, the sheet's title, the page's loaded data and, from the
 * link's data-drawer-focus, the name of the field the sheet opens on.
 */
export type DrawerState = {
	href: string;
	title: string;
	data: Record<string, unknown>;
	focus?: string;
};

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- each page declares its own data and form props
export type DrawerLoader = () => Promise<{ default: Component<any> }>;

/** The form pages that may open in a sheet, matched by pathname. */
export type DrawerRoutes = { match(pathname: string): DrawerLoader | undefined };

const PAGE = '/+page.svelte';
const PARAM = /^\[\w+\]$/;
const MATCHED = /^\[\w+=(\w+)\]$/;

/** A SvelteKit param matcher (`src/params/<name>.ts`'s `match`): takes a segment's decoded value. */
export type DrawerMatcher = (param: string) => boolean;

/** Where the pages are (`/src/routes` by default) and the matchers their `[param=matcher]` segments name. */
export type DrawerRoutesOptions = { base?: string; matchers?: Record<string, DrawerMatcher> };

// As SvelteKit ranks a segment: a fixed one first, then a parameter with a matcher, then a plain parameter.
const rank = (s: string) => (PARAM.test(s) ? 2 : MATCHED.test(s) ? 1 : 0);

const decoded = (s: string) => {
	try {
		return decodeURIComponent(s);
	} catch {
		return undefined;
	}
};

/**
 * Turns `import.meta.glob('/src/routes/**\/+page.svelte')` into the pages a `data-drawer` link may open. A
 * `[param]` segment matches one path segment and a `(group)` directory none; a `[param=matcher]` segment matches one
 * path segment that the matcher of that name, given in `options.matchers` (the app's `src/params/<matcher>.ts`
 * `match`), takes. A route with a rest or optional parameter, or a matcher not given, is refused here, by name, since
 * only SvelteKit's router can match it. The second argument may be the base alone, as before.
 */
export function drawerRoutes(
	pages: Record<string, () => Promise<unknown>>,
	options: string | DrawerRoutesOptions = {}
): DrawerRoutes {
	const { base = '/src/routes', matchers = {} } =
		typeof options === 'string' ? { base: options } : options;
	const routes = Object.entries(pages).map(([id, glob]) => {
		const load = glob as DrawerLoader;
		if (!id.startsWith(`${base}/`) || !id.endsWith(PAGE)) {
			throw new Error(`drawerRoutes: ${id} is not a +page.svelte under ${base}`);
		}
		const segments = id
			.slice(base.length, -PAGE.length)
			.split('/')
			.filter((s) => s !== '' && !/^\(.+\)$/.test(s));
		const bad = segments.find((s) => /[[\]]/.test(s) && !PARAM.test(s) && !MATCHED.test(s));
		if (bad !== undefined) {
			throw new Error(
				`drawerRoutes: ${id}: ${bad} cannot open in a sheet; only [param] and [param=matcher] segments can (no rest or optional parameters)`
			);
		}
		const tests: DrawerMatcher[] = [];
		for (const s of segments) {
			const name = MATCHED.exec(s)?.[1];
			if (name === undefined) continue;
			const matcher = Object.hasOwn(matchers, name) ? matchers[name] : undefined;
			if (typeof matcher !== 'function') {
				throw new Error(
					`drawerRoutes: ${id}: ${s} needs the ${name} matcher: pass { matchers: { ${name} } }, src/params/${name}.ts's match`
				);
			}
			tests.push(matcher);
		}
		const pattern = segments
			.map((s) =>
				PARAM.test(s)
					? '[^/]+'
					: MATCHED.test(s)
						? '([^/]+)'
						: s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
			)
			.join('/');
		const re = new RegExp(`^/${pattern}$`);
		const match = (pathname: string) => {
			const m = re.exec(pathname);
			return (
				m !== null &&
				tests.every((test, i) => {
					const value = decoded(m[i + 1]);
					return value !== undefined && test(value);
				})
			);
		};
		return { segments, match, load };
	});
	routes.sort((a, b) => {
		for (let i = 0; i < Math.min(a.segments.length, b.segments.length); i++) {
			const diff = rank(a.segments[i]) - rank(b.segments[i]);
			if (diff !== 0) return diff;
		}
		return 0;
	});
	return { match: (pathname) => routes.find((r) => r.match(pathname))?.load };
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

/** Where a failed save is told: an open FormSheet, or a FormFrame that is a page. */
type FormPlace = { sheet: boolean; fail(reason: string): void };
// The last one is the one in front: a sheet lies over the page that opened it.
const places: FormPlace[] = [];

/** Called by an open FormSheet and by FormFrame as a page, so `failedSave` reaches them; the returned function lets go. */
export function registerForm(place: FormPlace): () => void {
	places.push(place);
	return () => {
		places.splice(places.indexOf(place), 1);
	};
}

/** savedAs's Undo: the action it posts (with data) when the person taps Undo in the toast; message is toasted after. */
export type SavedUndo = {
	action: string;
	data?: Record<string, string>;
	label?: string;
	message?: string;
};

/** savedAs's options (PATTERNS P2). */
export type SavedOptions = {
	message: string;
	after?: 'close' | 'follow' | 'stay';
	inPlace?: boolean;
	undo?: SavedUndo;
};

const COULD_NOT_SAVE = "Couldn't save.";
// The design system's fixed sentences for a write that did not happen (DESIGN §8).
const OFFLINE = "No connection, so this wasn't saved. Try again when you're back online.";
const SERVER_ERROR =
	"Something went wrong on our side and this wasn't saved. Try again in a moment.";

/**
 * A save that did not happen: the form in front, in a sheet or as a page (`FormFrame`), keeps every value and shows an
 * alert, "Couldn't save." and the reason, until the next submit; with no such form, a toast says it.
 */
export function failedSave(reason: string): void {
	tell(places.at(-1), reason);
}

/** Tells a failure at the form that was sent, or in a toast once that form is gone. */
function tell(place: FormPlace | undefined, reason: string): void {
	if (place && places.includes(place)) {
		place.fail(reason);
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

/** Posts undo's action with its data as SvelteKit's enhance posts a form action; true when it was applied. */
async function postUndo(undo: SavedUndo): Promise<boolean> {
	const body = new FormData();
	for (const [name, value] of Object.entries(undo.data ?? {})) body.set(name, value);
	try {
		const res = await fetch(undo.action, {
			method: 'POST',
			body,
			headers: { 'x-sveltekit-action': 'true' }
		});
		const answer = (await res.json()) as { type?: string };
		return res.ok && (answer.type === 'success' || answer.type === 'redirect');
	} catch {
		return false;
	}
}

/** The toast of a save, with Undo when undo is given: Undo posts it, refreshes unless inPlace, and toasts again. */
function savedToast(message: string, undo: SavedUndo | undefined, inPlace: boolean): void {
	toast.dismiss();
	if (!undo) {
		toast(message);
		return;
	}
	const undoIt = async () => {
		const online = navigator.onLine;
		if (!(await postUndo(undo))) {
			toast.dismiss();
			toast.failure(`${COULD_NOT_SAVE} ${online ? SERVER_ERROR : OFFLINE}`, {
				retry: () => void undoIt()
			});
			return;
		}
		if (!inPlace) await refreshAll();
		toast.dismiss();
		toast(undo.message ?? 'Undone');
	};
	toast(message, { action: { label: undo.label ?? 'Undo', onClick: () => void undoIt() } });
}

/**
 * The submit function (`use:enhance={savedAs('User added')}`) of a form page that may open in a sheet. In a sheet,
 * a saved result closes it, refreshes the page under it and toasts the message; a refusal stays in the sheet with
 * the page's answer; a failure keeps the sheet and its values (`failedSave`), but a 404, the record gone, renders
 * the error page. Without a sheet the result is applied as SvelteKit's own `enhance` applies it, with the message in
 * a toast after a redirect, but for a failure other than a 404 (`failedSave`, in `FormFrame`'s alert).
 *
 * Options (PATTERNS P2) change what a save in a sheet does after: `after` is `close` (the default, as a string
 * message), `follow` (close and go where the action redirected, which loads that page afresh) or `stay` (keep the
 * sheet open with the form reset, for the next one); `inPlace` skips the refresh of the page under the sheet (it
 * shows the change itself); `undo` puts Undo in the toast, which posts `undo.action` with `undo.data`. Without
 * JavaScript the action's redirect lands on a page that shows `UndoAlert` with the same action; a post with
 * JavaScript carries the header `x-sveltekit-action` and gets the plain redirect, or the page says it a second time.
 *
 * A form is sent once: a second submit while the first waits for its answer is dropped (`once`).
 */
export function savedAs(options: string | SavedOptions): SubmitFunction {
	const {
		message,
		after = 'close',
		inPlace = false,
		undo
	}: SavedOptions = typeof options === 'string' ? { message: options } : options;
	return once(({ formElement }) => {
		const place = places.at(-1);
		return async ({ result, update }) => {
			// A 404 is the record gone (deleted elsewhere): no retry helps, so SvelteKit renders its error page.
			if (result.type === 'error' && result.status === 404) {
				await update();
				return;
			}
			if (result.type === 'error') {
				tell(place, result.status === undefined && !navigator.onLine ? OFFLINE : SERVER_ERROR);
				return;
			}
			// An open sheet keeps its refusal: its address may carry a query that the action's has not.
			if (!drawerOf(page.state) || result.type === 'failure') {
				await update({ reset: false, navigate: !places.at(-1)?.sheet });
				if (result.type === 'redirect') savedToast(message, undo, inPlace);
				return;
			}
			if (after === 'stay') {
				formElement.reset();
				if (!inPlace) await refreshAll();
				savedToast(message, undo, inPlace);
				return;
			}
			await closeAndWait();
			if (after === 'follow' && result.type === 'redirect') await goto(result.location);
			else if (!inPlace) await refreshAll();
			savedToast(message, undo, inPlace);
		};
	});
}
