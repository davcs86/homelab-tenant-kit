import { tick } from 'svelte';
import { invalidate, refreshAll } from '$app/navigation';
import { page } from '$app/state';
import { keepTyped } from './typed.js';
import { frontForm, isOpen, pageIsForm, sheetOpen, sheetsClosed, sheetsOpened } from './places.js';

/** How long until a question without an answer is asked again: twice as long each time, up to the maximum. */
const ASK_AGAIN_MS = 5000;
const ASK_AGAIN_MAX_MS = 300_000;
/** How long until a page that has just loaded loads once more: twice as long each time too, as its own code may ask. */
const NEXT_ROUND_MS = 500;
/** How long a caller waits for its load at most: a list that hangs gives the button back all the same. */
const SHOWN_WITHIN_MS = 5000;

/** Whether a load may start: `never` once nobody is signed in. */
type Answer = 'now' | 'later' | 'never';
/** A load that waits for its moment: `now` ends the wait for the next question. */
type Waiting = { now?: () => void };
/** A load of the page at `path`, and whether it was asked for again since it last started. */
type Rounds = Waiting & { path: string; again: boolean; done: Promise<void> };
/** The one waiting load of the page. */
let waiting: Rounds | undefined;
/** The page of each load that `landed` awaits. */
const landing: string[] = [];

/**
 * Loads the page's data again after a change, so the list shows what is stored: also after a save without an answer.
 * It asks for the data first and starts once they come, because a load that fails puts an error page in the page's
 * place; until then it asks again, ever more seldom and only while the page is seen, and an ended session ends it.
 * Where the load fails all the same, right after those data, it is asked for again likewise: until it lands the page
 * has given way to the error page of a server error, and what was typed there is gone.
 *
 * It waits for an open FormSheet, does nothing on a page in FormFrame, whose typed values it would replace, and is
 * dropped when the person goes to another page.
 *
 * A button whose second tap would store another entry awaits it in its submit function, inside `once`, and is busy
 * until then: the promise resolves once the page shows the data, or after 5 s, while the load goes on. It resolves at
 * once where nothing loads that the button could wait for, as under an open FormSheet.
 *
 * `load` is for a sheet or a form page with a list of its own, in place of the page's data: it starts once
 * GET /api/session answers, does not wait for the sheet, keeps what is typed itself, and is dropped when that sheet
 * closes; the page under it loads then.
 */
export async function loadAgain(load?: () => unknown): Promise<void> {
	if (load) return soon(loadOwn(load));
	if (pageIsForm()) return;
	const shown = loadPage();
	if (!sheetOpen()) await soon(shown);
}

const soon = (shown: Promise<void>) =>
	Promise.race([shown, new Promise<void>((resolve) => setTimeout(resolve, SHOWN_WITHIN_MS))]);

function focusTitle(): void {
	const title = document.querySelector('h1');
	if (!title) return;
	title.tabIndex = -1;
	title.focus({ preventScroll: true });
}

/** Whether the page has given way to an error page that passes; its error keeps the status, `page.status` may not. */
const failed = () => page.error !== null && passes(page.error.status);

/**
 * Awaits a load of the page's data by SvelteKit: false when a sheet that opened or closed stopped it, or it ended in
 * an error page that passes.
 */
export async function landed(load: () => Promise<void>): Promise<boolean> {
	// Only the sheet's part: a page may keep something of its own there as its data change.
	const drawer = () => (page.state as { drawer?: unknown }).drawer;
	const under = drawer();
	const opened = sheetsOpened();
	const path = page.url.pathname;
	landing.push(path);
	try {
		await load();
		await tick();
	} finally {
		landing.splice(landing.indexOf(path), 1);
	}
	if (page.url.pathname !== path) return true;
	return !failed() && drawer() === under && opened === sheetsOpened();
}

/**
 * Makes a load of the app's own that a sheet stopped as it opened, once that sheet has closed: under it a load that
 * fails would take the sheet away. SvelteKit keeps the load for the next invalidation, whatever that is for. One of the
 * kit's comes again without it; one for a page that the person has left does not count.
 */
export function resume(): void {
	const { pathname } = page.url;
	if (landing.includes(pathname) || waiting?.path === pathname) return;
	void keepTyped(() => invalidate(() => false, true));
}

/** Loads the page's data and keeps what is typed. */
async function refresh(): Promise<void> {
	const focused = document.activeElement;
	await keepTyped(refreshAll);
	await tick();
	// It went with the old list, such as the row of a revoked token.
	if (focused !== document.body && document.activeElement === document.body) focusTitle();
}

/** `loadAgain()`, also on a page in FormFrame. Resolves once the data are there, or no longer wanted. */
export function loadPage(): Promise<void> {
	const path = page.url.pathname;
	if (waiting?.path === path) {
		waiting.again = true;
		waiting.now?.();
		return waiting.done;
	}
	const mine: Rounds = { path, again: true, done: Promise.resolve() };
	waiting = mine;
	return (mine.done = rounds(mine));
}

async function rounds(mine: Rounds): Promise<void> {
	const { path } = mine;
	const wanted = () => waiting === mine && page.url.pathname === path;
	let wait = NEXT_ROUND_MS;
	while (mine.again && wanted()) {
		await sheetsClosed();
		if (!(await granted(dataCome, wanted, mine))) break;
		if (sheetOpen()) continue;
		mine.again = false;
		if (!(await landed(refresh))) mine.again = true;
		if (failed()) wait = Math.max(wait, ASK_AGAIN_MS);
		if (mine.again) await pause(wait, mine);
		wait = Math.min(wait * 2, ASK_AGAIN_MAX_MS);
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
	const res = await fetch('/api/session');
	if (res.status !== 200) return res.status === 401 ? 'never' : 'later';
	// Another site's page in its place throws, and is asked later.
	await res.json();
	return 'now';
}

/** Whether a status may be another one soon: the server cannot answer, or refuses only for now. */
const passes = (status: number) => status >= 500 || [408, 425, 429].includes(status);

type Loaded = {
	type?: string;
	location?: string;
	nodes?: ({ type: string; error?: { status?: number } } | null)[];
};

/** Whether the page's data come, by the request with which SvelteKit loads them: a server that cannot answer is asked later. */
async function dataCome(): Promise<Answer> {
	const { pathname, search } = page.url;
	const res = await fetch(`${pathname.replace(/\/$/, '')}/__data.json${search}`);
	if (!res.ok) return res.status === 401 ? 'never' : passes(res.status) ? 'later' : 'now';
	// What a load streams follows in lines of its own.
	const [first] = (await res.text()).split('\n', 1);
	let data: Loaded;
	try {
		data = JSON.parse(first) as Loaded;
	} catch {
		// Another version of SvelteKit may load the data from another address.
		return signedIn();
	}
	if (data.type === 'redirect')
		return new URL(data.location ?? '', location.href).pathname === '/login' ? 'never' : 'now';
	const failed = data.nodes?.some((n) => n?.type === 'error' && passes(n.error?.status ?? 500));
	return failed ? 'later' : 'now';
}

/**
 * Waits `ms`, or until the connection is back, the page is seen again or `load.now` is called: true then. It does not
 * end while the page is hidden.
 */
function pause(ms: number, load: Waiting): Promise<boolean> {
	return new Promise((resolve) => {
		const done = new AbortController();
		const end = (early: boolean) => {
			if (document.hidden) return;
			clearTimeout(timer);
			done.abort();
			resolve(early);
		};
		const timer = setTimeout(end, ms, false);
		const soon = () => end(true);
		addEventListener('online', soon, { signal: done.signal });
		document.addEventListener('visibilitychange', soon, { signal: done.signal });
		load.now = soon;
	});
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
		wait = (await pause(wait, load)) ? ASK_AGAIN_MS : Math.min(wait * 2, ASK_AGAIN_MAX_MS);
	}
	return false;
}
