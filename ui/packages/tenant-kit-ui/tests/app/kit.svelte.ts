// Stands in for SvelteKit's `$app/navigation`, `$app/state` and `$app/forms`, which exist only inside a SvelteKit
// app. Shallow routing keeps its states here, with one history entry each, so Back pops them as in the browser.
// The package test loads it on the server too, where there is no window.
import type { ActionResult, SubmitFunction } from '$app/forms';
import type { OnNavigate } from '$app/navigation';
import { onMount, tick } from 'svelte';
import { SvelteURL } from 'svelte/reactivity';

type PageState = Record<string, unknown>;

export const page = $state<{
	url: URL;
	state: PageState;
	form: unknown;
	status: number;
	error: { status: number; message: string } | null;
	data: PageState;
}>({
	url: new SvelteURL(globalThis.location?.href ?? 'http://localhost/'),
	state: {},
	form: null,
	status: 200,
	error: null,
	data: { user: { username: 'sam' } }
});

let underWay = $state.raw<Promise<void> | null>(null);

/** The navigation under way, which `kit.leave` starts. */
export const navigating = {
	get complete() {
		return underWay;
	}
};

/** A new version of the app is on the server when `kit.updated` is set. */
export const updated = { current: false, check: async () => kit.updated };

/** What the fake answers, and what it was asked; `reset` restores it between tests. */
export const kit = {
	preload: (href: string): unknown => ({ type: 'loaded', status: 200, data: { href } }),
	result: { type: 'success', status: 200, location: '/' } as ActionResult,
	/** The addresses the server was asked for by preloadData. */
	preloads: [] as string[],
	gotos: [] as string[],
	refreshes: 0,
	/** The status of each error result the page applied (SvelteKit renders its error page). */
	errors: [] as number[],
	submissions: [] as Record<string, FormDataEntryValue>[],
	/** The query each submission was sent with. */
	queries: [] as string[],
	/** While it is set, a submission waits for it before its answer, as on a slow line. */
	held: undefined as Promise<void> | undefined,
	/** Whether a submission is also requested from its action's address, so that the browser reports its end. */
	requests: false,
	updated: false,
	/** While it is set, a load of the page's data waits for it, as on a slow line. */
	loading: undefined as Promise<void> | undefined,
	/** While it is set, a load ends in an error page with this status. */
	failing: undefined as number | undefined,
	/** Runs when the page's data loads, as the page's own fields then take the stored values. */
	loaded: () => {},
	/**
	 * The person follows a link to pathname, whose page `arrives` puts there once `load` is over. As in SvelteKit, a
	 * sheet that opens meanwhile, or Back, calls it off.
	 */
	async leave(pathname: string, arrives: () => void = () => {}, load?: Promise<void>) {
		if (load) {
			const since = moves;
			underWay = load;
			await load;
			if (moves !== since) return;
		}
		arrived();
		const depth = ((history.state as Record<string, number> | null)?.[DEPTH] ?? 0) + 1;
		page.state = states[depth] = {};
		address = addresses[depth] = undefined;
		history.pushState({ [DEPTH]: depth }, '', pathname);
		page.url.pathname = pathname;
		arrives();
		await tick();
		underWay = null;
	},
	reset() {
		this.preload = (href) => ({ type: 'loaded', status: 200, data: { href } });
		this.result = { type: 'success', status: 200, location: '/' };
		this.preloads = [];
		this.gotos = [];
		this.refreshes = 0;
		this.errors = [];
		this.submissions = [];
		this.queries = [];
		this.held = undefined;
		this.requests = false;
		this.updated = false;
		this.loading = undefined;
		this.failing = undefined;
		this.loaded = () => {};
		arrived();
		underWay = null;
		page.form = null;
		page.status = 200;
		page.error = null;
	}
};

const states: PageState[] = [{}];
/** The address each history entry shows: a sheet's page has its own, though page.url stays the page's under it. */
const addresses: (string | undefined)[] = [undefined];
let address: string | undefined;
const DEPTH = 'tenantKitFakeDepth';

/** How often the person has gone somewhere, a sheet and Back included. */
let moves = 0;

globalThis.window?.addEventListener('popstate', (event) => {
	moves++;
	underWay = null;
	const depth = (event.state as Record<string, number> | null)?.[DEPTH] ?? 0;
	// To a sheet's entry SvelteKit navigates, though the page under the sheet stays: page.form goes.
	const after = addresses[depth] === undefined ? undefined : toSheet();
	page.state = states[depth] ?? {};
	address = addresses[depth];
	void after?.();
});

type Hook = (navigation: OnNavigate) => unknown;
const hooks: Hook[] = [];

export function onNavigate(hook: Hook): void {
	onMount(() => {
		hooks.push(hook);
		return () => void hooks.splice(hooks.indexOf(hook), 1);
	});
}

function toSheet(): () => Promise<void> {
	const navigation = { type: 'popstate', shallow: true } as OnNavigate;
	const then = hooks.map((hook) => hook(navigation));
	arrived();
	page.form = null;
	page.status = 200;
	return async () => {
		await tick();
		for (const go of then) if (typeof go === 'function') go();
	};
}

/** The last answer of preloadData, which SvelteKit gives again for the same address, however old it is. */
let last: { key: string; answer: Promise<unknown> } | undefined;
/** The page's data are to load: also once a sheet has stopped their load, and the next invalidation then makes it. */
let owed = false;
/** Each load of the page's data takes the place of the one before it. */
let turn = {};

/** What a navigation leaves behind. */
function arrived(): void {
	last = undefined;
	owed = false;
}

export async function preloadData(href: string) {
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- the asked address, not page state
	const { pathname, search, searchParams } = new URL(href, location.href);
	const key = pathname + search;
	if (last?.key !== key) {
		// The server gets the parameters, not the query as it is spelled.
		const asked = pathname + (searchParams.size ? `?${searchParams}` : '');
		kit.preloads.push(asked);
		const mine = { key, answer: (async () => kit.preload(asked))() };
		last = mine;
		// SvelteKit does not keep an answer that failed.
		void mine.answer.then((answer) => {
			if (last === mine && (answer as { type: string }).type === 'error') last = undefined;
		});
	}
	return last.answer;
}

type GotoOptions = { state?: PageState; shallow?: boolean; replace?: boolean };

/** A shallow `goto` takes one history entry (or replaces the current one); any other is recorded, not made. */
export async function goto(url: string | URL, opts: GotoOptions = {}): Promise<void> {
	if (!opts.shallow) {
		kit.gotos.push(String(url));
		arrived();
		return;
	}
	moves++;
	underWay = null;
	const current = (history.state as Record<string, number> | null)?.[DEPTH] ?? 0;
	const depth = opts.replace ? current : current + 1;
	states[depth] = opts.state ?? {};
	address = addresses[depth] = String(url);
	if (!opts.replace) history.pushState({ [DEPTH]: depth }, '', url);
	page.state = states[depth];
}

/** SvelteKit drops a load when the person goes anywhere while it runs, also into a sheet. False: nothing was loaded. */
async function load(): Promise<boolean> {
	last = undefined;
	const mine = (turn = {});
	if (!owed) return false;
	kit.refreshes++;
	const since = moves;
	if (kit.loading) await kit.loading;
	if (moves !== since || turn !== mine) return false;
	owed = false;
	if (kit.failing || page.error) {
		page.status = kit.failing ?? 200;
		page.error = kit.failing ? { status: kit.failing, message: 'x' } : null;
	}
	kit.loaded();
	return true;
}

export async function refreshAll(): Promise<void> {
	owed = true;
	await load();
}

/** No page of the tests depends on a resource, so it loads only what refreshAll still has open. */
export async function invalidate(
	_resource: string | URL | ((url: URL) => boolean),
	keepState = false
): Promise<void> {
	if ((await load()) && !keepState) page.state = {};
}

/** Only for a refusal: the page gets its form anew. */
export async function applyAction(result: ActionResult): Promise<void> {
	if (result.type !== 'failure') throw new Error(`not in this stand-in: ${result.type}`);
	page.status = result.status;
	page.form = result.data;
	await tick();
}

export const deserialize = (text: string): ActionResult => JSON.parse(text) as ActionResult;

/** Posts nothing: the submission answers `kit.result`, through the page's submit function as SvelteKit's does. */
export function enhance(form: HTMLFormElement, submit?: SubmitFunction) {
	async function onsubmit(event: SubmitEvent) {
		event.preventDefault();
		// eslint-disable-next-line svelte/prefer-svelte-reactivity -- the action's URL, not page state
		const action = new URL(form.action);
		const formData = new FormData(form);
		let cancelled = false;
		const controller = new AbortController();
		const callback = await submit?.({
			action,
			formData,
			formElement: form,
			controller,
			submitter: event.submitter,
			cancel: () => (cancelled = true)
		});
		if (cancelled) return;
		kit.submissions.push(Object.fromEntries(formData));
		kit.queries.push(action.search);
		await kit.held;
		if (kit.requests)
			await fetch(action, { method: 'POST', signal: controller.signal })
				.then((answer) => answer.text())
				.catch(() => {});
		// SvelteKit calls nothing back for an aborted request.
		if (controller.signal.aborted) return;
		const result = kit.result;
		const update = async (opts: { navigate?: boolean; reset?: boolean } = {}) => {
			// SvelteKit goes to where the action is, unless told not to, when the address is another one, query included.
			const lands = result.type === 'redirect' ? undefined : result.location;
			if (opts.navigate !== false && address !== undefined && lands && lands !== address) {
				kit.gotos.push(lands);
				states[(history.state as Record<string, number> | null)?.[DEPTH] ?? 0] = {};
				page.state = {};
				address = undefined;
			}
			if (result.type === 'failure') page.form = result.data;
			if (result.type === 'success') {
				if (opts.reset !== false) form.reset();
				// The load takes a while, so a bound field has the reset's value first.
				await tick();
				await refreshAll();
				// SvelteKit applies the result last, also over an error page, which keeps its error.
				page.status = result.status;
			}
			if (result.type === 'redirect') kit.gotos.push(result.location);
			if (result.type === 'error') kit.errors.push(result.status ?? 0);
		};
		if (typeof callback === 'function') {
			await callback({ action, formData, formElement: form, update, result });
		} else {
			await update();
		}
	}
	form.addEventListener('submit', onsubmit);
	return { destroy: () => form.removeEventListener('submit', onsubmit) };
}
