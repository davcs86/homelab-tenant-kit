import { refreshAll } from '$app/navigation';
import { page } from '$app/state';
import { keepTyped } from './typed.js';
import { frontForm, isOpen, pageIsForm, sheetOpen, sheetsClosed, sheetsOpened } from './places.js';

/** How long until the question who is signed in is asked again (DESIGN §8.2). */
const ASK_AGAIN_MS = 5000;

/** A load that waits for its moment: `now` ends the wait for the next question. */
type Waiting = { now?: () => void };
/** The one waiting load of the page, and whether it was asked for again since it last started. */
let waiting: (Waiting & { path: string; again: boolean }) | undefined;

/**
 * Loads the page's data again after a change, so the list shows what is stored: also after a save without an answer.
 * It is not awaited. It starts once GET /api/session has answered 200, because a load without a connection would put an
 * error page in the page's place; until then the question is asked again, and a 401 ends it. It waits for an open
 * FormSheet, does nothing on a page in FormFrame, whose typed values it would replace, and is dropped when the person
 * goes to another page.
 *
 * `load` is for a sheet or a form page with a list of its own, in place of the page's data: it does not wait for the
 * sheet, keeps what is typed itself, and is dropped when that sheet closes; the page under it loads then.
 */
export function loadAgain(load?: () => unknown): void {
	if (load) void loadOwn(load);
	else if (!pageIsForm()) void loadPage();
}

/** Loads the page's data and keeps what is typed: false when SvelteKit dropped the load, as a sheet opened over it. */
async function refreshed(): Promise<boolean> {
	const { state } = page;
	const opened = sheetsOpened();
	await keepTyped(refreshAll);
	return page.state === state && opened === sheetsOpened();
}

/** Loads the page's data at once, after a stored change; if a sheet drops that load, again when the sheet closes. */
export async function loadNow(): Promise<void> {
	const path = page.url.pathname;
	if (!(await refreshed()) && page.url.pathname === path) loadAgain();
}

async function loadPage(): Promise<void> {
	const path = page.url.pathname;
	if (waiting?.path === path) {
		waiting.again = true;
		waiting.now?.();
		return;
	}
	const mine = (waiting = { path, again: true } as NonNullable<typeof waiting>);
	const wanted = () => waiting === mine && page.url.pathname === path;
	while (mine.again && wanted()) {
		await sheetsClosed();
		if (!(await signedIn(wanted, mine))) break;
		if (sheetOpen()) continue;
		mine.again = false;
		if (!(await refreshed())) mine.again = true;
	}
	if (waiting === mine) waiting = undefined;
}

async function loadOwn(load: () => unknown): Promise<void> {
	const path = page.url.pathname;
	const place = frontForm();
	const here = () => page.url.pathname === path;
	const wanted = () => here() && (place === undefined || isOpen(place));
	if (await signedIn(wanted, {})) await load();
	else if (here() && place?.sheet && !isOpen(place)) loadAgain();
}

/** Asks who is signed in until somebody is: false when nobody is, or when the load is no longer wanted. */
async function signedIn(wanted: () => boolean, load: Waiting): Promise<boolean> {
	while (wanted()) {
		const status = await fetch('/api/session').then(
			(res) => res.status,
			() => 0
		);
		if (status === 200) return wanted();
		if (status === 401) return false;
		await new Promise<void>((resolve) => {
			const done = new AbortController();
			const now = () => {
				clearTimeout(timer);
				done.abort();
				resolve();
			};
			const timer = setTimeout(now, ASK_AGAIN_MS);
			addEventListener('online', now, { signal: done.signal });
			document.addEventListener('visibilitychange', () => document.hidden || now(), {
				signal: done.signal
			});
			load.now = now;
		});
	}
	return false;
}
