import { getContext, setContext, type Component } from 'svelte';
import type { ActionResult, SubmitFunction } from '$app/forms';
import { goto } from '$app/navigation';
import { navigating, page } from '$app/state';
import { toast } from '../components/toaster/toast.js';
import { once } from './once.js';
import { loadAgain, loadPage } from './load-again.js';
import { frontForm } from './places.js';
import { postAction, type PostData } from './post-action.js';
import { awayFailure, saveFailure, tell, unanswered } from './save-failure.js';
import { arrived, stillAt } from './still-at.js';
import { keepTyped } from './typed.js';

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

let closing: Promise<void> | undefined;

/** Closes the open sheet: Back, so the history entry it pushed goes with it. Resolves once the sheet has gone. */
export function closeDrawer(): Promise<void> {
	return (closing ??= goBack().finally(() => (closing = undefined)));
}

/** How a mounted DrawerHost opens a page: resolves false when the page is not one of its routes. */
type DrawerOpener = (
	from: HTMLElement | null,
	href: string,
	title: string,
	focus: string | undefined
) => Promise<boolean>;
const hosts = new Set<DrawerOpener>();

/** A DrawerHost's own: makes it one that `openDrawer` asks. Returns what takes it away again. */
export function registerDrawerHost(open: DrawerOpener): () => void {
	hosts.add(open);
	return () => hosts.delete(open);
}

/**
 * Opens a page in a sheet as a click on its `data-drawer` link would (kit v1.8), for a control that is not a link:
 * an action of a `Menu`. `from` gets the focus back when the sheet closes: the menu's trigger, since the row of the
 * menu is gone by then. A page no mounted DrawerHost opens is visited instead.
 */
export async function openDrawer(
	href: string,
	title: string,
	options: { from?: HTMLElement | null; focus?: string } = {}
): Promise<void> {
	for (const open of hosts) {
		if (await open(options.from ?? null, href, title, options.focus)) return;
	}
	await goto(href);
}

let opening: { href: string; from: string } | undefined;
const shownPage = () => page.url.pathname + page.url.search;

/**
 * Runs `open` for a tap on a link to a sheet, but not again while that sheet still opens. After its load `open` awaits
 * `latest`, which waits for a sheet or a page still on its way: false once another link was tapped or the page was left.
 */
export async function openOnce(
	href: string,
	open: (latest: () => Promise<boolean>) => Promise<void>
): Promise<void> {
	// The address is the sheet's before the sheet lies over its link, and until a sheet on its way out has gone.
	const shown = !closing && new URL(href, location.href).href === location.href;
	const from = shownPage();
	if ((opening?.href === href && opening.from === from) || shown) return;
	const mine = (opening = { href, from });
	// A page tapped before the sheet: the sheet takes its place. A later one is waited for, or the sheet would stop it.
	const before = navigating.complete;
	try {
		await open(async () => {
			await closing;
			await arrived(before);
			return opening === mine && shownPage() === from;
		});
	} finally {
		if (opening === mine) opening = undefined;
	}
}

/** savedAs's Undo: the action it posts (with data) when the person taps Undo in the toast; message is toasted after. */
export type SavedUndo = {
	action: string;
	data?: PostData;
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

async function goBack(): Promise<void> {
	const { state } = page;
	history.back();
	for (let i = 0; i < 100 && page.state === state; i++) {
		await new Promise((r) => setTimeout(r, 20));
	}
}

/** Posts undo's action. An Undo has no form to open again, so a refusal is an error, with the message it came with. */
async function postUndo(undo: SavedUndo): Promise<ActionResult> {
	const answer = await postAction(undo.action, undo.data);
	if (answer.type !== 'failure') return answer;
	const { status, data } = answer;
	const message = typeof data?.message === 'string' ? data.message : '';
	return { type: 'error', status, error: { status, message } };
}

/** The toast of a save, with Undo when undo is given: Undo posts it, refreshes unless inPlace, and toasts again. */
function savedToast(message: string, undo: SavedUndo | undefined, inPlace: boolean): void {
	if (!undo) {
		toast(message);
		return;
	}
	// A leaving toast still takes a tap, and each tap would post.
	let sent = false;
	const undoIt = async () => {
		const online = navigator.onLine;
		const result = await postUndo(undo);
		const lost = unanswered(result, online);
		const failure = awayFailure(result, online);
		if (!inPlace && (lost || !failure)) loadAgain();
		if (failure) {
			// The Undo of a delete adds the entry anew: without an answer, a second one could add it twice.
			const again = !lost && failure.offer !== 'reload';
			toast.failure(failure, { retry: again ? () => void undoIt() : undefined });
			return;
		}
		toast(undo.message ?? 'Undone');
	};
	const onClick = () => {
		if (!sent) void undoIt();
		sent = true;
	};
	toast(message, { action: { label: undo.label ?? 'Undo', onClick } });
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
 * A form is sent once: a second submit while the first waits for its answer is dropped (`once`). Somebody who has left
 * the form before the answer stays where they are, and reads there in a toast what became of it.
 */
export function savedAs(options: string | SavedOptions): SubmitFunction {
	const {
		message,
		after = 'close',
		inPlace = false,
		undo
	}: SavedOptions = typeof options === 'string' ? { message: options } : options;
	return once(({ formElement }) => {
		const place = frontForm();
		const online = navigator.onLine;
		const here = stillAt(formElement);
		const from = page.url.href;
		return async ({ result, update }) => {
			if (!(await here())) {
				// They stay where they are now, and once's update loads that page, or says what did not work.
				if (!awayFailure(result, online)) {
					const base = result.type === 'redirect' ? new URL(result.location, from) : from;
					const away = undo && { ...undo, action: new URL(undo.action, base).href };
					savedToast(message, away, inPlace);
				}
				await update();
				return;
			}
			// A 404 is the record gone (deleted elsewhere): no retry helps, so SvelteKit renders its error page.
			if (result.type === 'error' && result.status === 404) {
				await update();
				return;
			}
			const failure = saveFailure(result, online);
			if (failure) {
				tell(place, failure);
				return;
			}
			// An open sheet keeps its refusal: its address may carry a query that the action's has not.
			if (!place?.sheet || !drawerOf(page.state) || result.type === 'failure') {
				const applied = update({ reset: false, navigate: !place?.sheet });
				if (result.type === 'redirect') savedToast(message, undo, inPlace);
				await applied;
				return;
			}
			if (after === 'stay') {
				// What was typed since is the next one already.
				await keepTyped(() => formElement.reset());
				if (!inPlace) loadAgain();
				savedToast(message, undo, inPlace);
				return;
			}
			// The load below also serves an earlier save that got no answer.
			if (!inPlace) place.unanswered = false;
			await closeDrawer();
			// The toast does not wait for the load, which can be slow or fail.
			if (after === 'follow' && result.type === 'redirect') void goto(result.location);
			else if (!inPlace) void loadPage();
			savedToast(message, undo, inPlace);
		};
	});
}
