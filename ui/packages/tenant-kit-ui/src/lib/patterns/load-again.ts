import { tick } from 'svelte';
import { refreshAll } from '$app/navigation';
import { page } from '$app/state';
import { keepTyped } from './typed.js';
import { frontForm, isOpen, pageIsForm, sheetOpen, sheetsClosed, sheetsOpened } from './places.js';

/** How long until a question without an answer is asked again: twice as long each time, up to the maximum. */
const ASK_AGAIN_MS = 5000;
const ASK_AGAIN_MAX_MS = 300_000;

/** Whether a load may start: `never` once nobody is signed in. */
type Answer = 'now' | 'later' | 'never';
/** A load that waits for its moment: `now` ends the wait for the next question. */
type Waiting = { now?: () => void };
/** The one waiting load of the page, and whether it was asked for again since it last started. */
let waiting: (Waiting & { path: string; again: boolean }) | undefined;

/**
 * Loads the page's data again after a change, so the list shows what is stored: also after a save without an answer.
 * It is not awaited. It asks for the data first and starts once they come, because a load that fails would put an error
 * page in the page's place; until then it asks again, ever more seldom and only while the page is seen, and an ended
 * session ends it. It waits for an open FormSheet, does nothing on a page in FormFrame, whose typed values it would
 * replace, and is dropped when the person goes to another page.
 *
 * `load` is for a sheet or a form page with a list of its own, in place of the page's data: it starts once
 * GET /api/session answers, does not wait for the sheet, keeps what is typed itself, and is dropped when that sheet
 * closes; the page under it loads then.
 */
export function loadAgain(load?: () => unknown): void {
	if (load) void loadOwn(load);
	else if (!pageIsForm()) void loadPage();
}

function focusTitle(): void {
	const title = document.querySelector('h1');
	if (!title) return;
	title.tabIndex = -1;
	title.focus({ preventScroll: true });
}

/** Loads the page's data and keeps what is typed: false when SvelteKit dropped the load, as a sheet opened over it. */
async function refreshed(): Promise<boolean> {
	const { state } = page;
	const opened = sheetsOpened();
	const focused = document.activeElement;
	await keepTyped(refreshAll);
	await tick();
	// It went with the old list, such as the row of a revoked token.
	if (focused !== document.body && document.activeElement === document.body) focusTitle();
	return page.state === state && opened === sheetsOpened();
}

/** `loadAgain()`, also on a page in FormFrame. */
export async function loadPage(): Promise<void> {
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
		if (!(await granted(dataCome, wanted, mine))) break;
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
	if (await granted(signedIn, wanted, {})) await load();
	else if (here() && place?.sheet && !isOpen(place)) loadAgain();
}

/** Whether anybody is signed in. */
async function signedIn(): Promise<Answer> {
	const { status } = await fetch('/api/session');
	return status === 200 ? 'now' : status === 401 ? 'never' : 'later';
}

type Loaded = {
	type?: string;
	location?: string;
	nodes?: ({ type: string; error?: { status?: number } } | null)[];
};

/** Whether the page's data come, by the request with which SvelteKit loads them: a server that cannot answer is asked later. */
async function dataCome(): Promise<Answer> {
	const { pathname, search } = page.url;
	const res = await fetch(`${pathname.replace(/\/$/, '')}/__data.json${search}`);
	if (!res.ok) return res.status === 401 ? 'never' : res.status < 500 ? 'now' : 'later';
	// What a load streams follows in lines of its own.
	const data = JSON.parse((await res.text()).split('\n', 1)[0]) as Loaded;
	if (data.type === 'redirect')
		return new URL(data.location ?? '', location.href).pathname === '/login' ? 'never' : 'now';
	const failed = data.nodes?.some((n) => n?.type === 'error' && (n.error?.status ?? 500) >= 500);
	return failed ? 'later' : 'now';
}

/** Asks until the load may start: false when nobody is signed in, or when the load is no longer wanted. */
async function granted(
	ask: () => Promise<Answer>,
	wanted: () => boolean,
	load: Waiting
): Promise<boolean> {
	let wait = ASK_AGAIN_MS;
	while (wanted()) {
		// No answer, or not the app's.
		const answer = await ask().catch(() => 'later');
		if (answer !== 'later') return answer === 'now' && wanted();
		await new Promise<void>((resolve) => {
			const done = new AbortController();
			let next = Math.min(wait * 2, ASK_AGAIN_MAX_MS);
			const now = () => {
				if (document.hidden) return;
				clearTimeout(timer);
				done.abort();
				wait = next;
				resolve();
			};
			const timer = setTimeout(now, wait);
			const soon = () => {
				next = ASK_AGAIN_MS;
				now();
			};
			addEventListener('online', soon, { signal: done.signal });
			document.addEventListener('visibilitychange', soon, { signal: done.signal });
			load.now = soon;
		});
	}
	return false;
}
