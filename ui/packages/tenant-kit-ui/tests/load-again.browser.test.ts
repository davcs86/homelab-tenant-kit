import { page, userEvent } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ActionResult } from '$app/forms';
import { loadAgain, toast } from '../src/lib/index.js';
import { kit, page as appPage } from './app/kit.svelte.js';
import AddDoseHarness from './fixtures/AddDoseHarness.svelte';
import FormPageHarness from './fixtures/FormPageHarness.svelte';
import InPlaceForm from './fixtures/InPlaceForm.svelte';
import SavedAsHarness from './fixtures/SavedAsHarness.svelte';
import { saved } from './fixtures/saved-options.js';
import { closeAnyDrawer, renderInMain } from './render.js';

const LOST = { type: 'error', error: { status: 500, message: 'x' } } as ActionResult;
const STORED = { type: 'success', status: 200, location: '/' } as ActionResult;

/** The status of what is asked before a load (0: no answer), its body, and how often it was asked. */
let status = 200;
let body = '{"type":"data","nodes":[null,{"type":"data","data":[],"uses":{}}]}';
let asked = 0;
const good = body;
/** What /api/session answers with a 200. */
const SESSION = '{"username":"sam"}';
let session = SESSION;

const home = appPage.url.pathname;
/** What the app answers for a page's data once the session has ended. */
const SIGNED_OUT = '{"type":"redirect","location":"/login?next=%2Fitems"}';
const hidden = (is: boolean) =>
	Object.defineProperty(document, 'hidden', { configurable: true, get: () => is });

beforeEach(() => {
	kit.reset();
	toast.dismiss();
	status = 200;
	body = good;
	asked = 0;
	session = SESSION;
	vi.stubGlobal('fetch', async (url: string) => {
		asked++;
		if (status === 0) throw new TypeError('Failed to fetch');
		if (url === '/api/session') return new Response(session, { status });
		expect(url).toBe(`${appPage.url.pathname}/__data.json`.replace('//', '/') + appPage.url.search);
		return new Response(body, { status });
	});
});
afterEach(async () => {
	await closeAnyDrawer();
	// Ends a question that is still asked.
	hidden(false);
	status = 200;
	body = SIGNED_OUT;
	vi.useRealTimers();
	await soon();
	dispatchEvent(new Event('online'));
	await soon();
	saved.options = 'Item added';
	appPage.url.pathname = home;
	vi.unstubAllGlobals();
});

async function openSheet() {
	const screen = await renderInMain(SavedAsHarness, {});
	await screen.getByRole('link', { name: 'Add item' }).click();
	const sheet = page.getByRole('dialog', { name: 'Add item' });
	await expect.element(sheet).toBeVisible();
	return {
		sheet,
		save: () => sheet.getByRole('button', { name: 'Add item' }).click(),
		close: async () => {
			await userEvent.keyboard('{Escape}');
			await expect.element(sheet).not.toBeInTheDocument();
		}
	};
}
const soon = () => new Promise((resolve) => setTimeout(resolve, 60));

describe('loadAgain (KIT-67)', () => {
	it('loads the page once its data comes', async () => {
		loadAgain();
		expect(kit.refreshes).toBe(0);
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		expect(asked).toBe(1);
	});

	it('nobody signed in ends the asking', async () => {
		body = SIGNED_OUT;
		loadAgain();
		await vi.waitFor(() => expect(asked).toBe(1));
		await soon();
		dispatchEvent(new Event('online'));
		await soon();
		expect([asked, kit.refreshes]).toEqual([1, 0]);
		status = 401;
		const own = vi.fn();
		loadAgain(own);
		await vi.waitFor(() => expect(asked).toBe(2));
		await soon();
		dispatchEvent(new Event('online'));
		await soon();
		expect(asked).toBe(2);
		expect(own).not.toHaveBeenCalled();
	});

	it('an answer the app means, such as that the record is gone, is loaded and shown', async () => {
		body = '{"type":"data","nodes":[null,{"type":"error","error":{"status":404,"message":""}}]}';
		loadAgain();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
	});

	it('asks ever more seldom, and not while nobody sees the page', async () => {
		vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
		status = 0;
		loadAgain();
		await vi.waitUntil(() => asked === 1);
		const asks: number[] = [];
		for (let minute = 0; minute < 30; minute++) {
			await vi.advanceTimersByTimeAsync(60_000);
			asks.push(asked);
		}
		// After 5, 10, 20, 40, 80 and 160 s, then every 5 minutes.
		expect([asks[0], asks[4], asks[29]]).toEqual([4, 6, 11]);
		hidden(true);
		document.dispatchEvent(new Event('visibilitychange'));
		await vi.advanceTimersByTimeAsync(3_600_000);
		dispatchEvent(new Event('online'));
		await vi.advanceTimersByTimeAsync(0);
		expect(asked).toBe(11);
		hidden(false);
		document.dispatchEvent(new Event('visibilitychange'));
		await vi.waitUntil(() => asked === 12);
		// Somebody is there again: the next question comes soon.
		await vi.advanceTimersByTimeAsync(5_100);
		expect(asked).toBe(13);
	});

	it('a load that fails after its data came is asked for again, ever more seldom, while the page is seen', async () => {
		vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
		kit.failing = 503;
		loadAgain();
		await vi.waitUntil(() => kit.refreshes === 1);
		await vi.advanceTimersByTimeAsync(4_900);
		expect(kit.refreshes).toBe(1);
		const loads: number[] = [];
		for (let minute = 0; minute < 30; minute++) {
			await vi.advanceTimersByTimeAsync(60_000);
			loads.push(kit.refreshes);
		}
		expect([loads[0], loads[4], loads[29]]).toEqual([4, 6, 11]);
		hidden(true);
		document.dispatchEvent(new Event('visibilitychange'));
		await vi.advanceTimersByTimeAsync(3_600_000);
		expect(kit.refreshes).toBe(11);
		kit.failing = undefined;
		hidden(false);
		document.dispatchEvent(new Event('visibilitychange'));
		await vi.waitUntil(() => kit.refreshes === 12);
		expect(appPage.error).toBe(null);
		await vi.advanceTimersByTimeAsync(3_600_000);
		expect(kit.refreshes).toBe(12);
	});

	it('an error page that the app means is not asked again, and none is once the person has left', async () => {
		vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
		for (const [failing, path] of [
			[404, home],
			[403, home],
			[503, '/elsewhere']
		] as const) {
			kit.failing = failing;
			const before = kit.refreshes;
			loadAgain();
			await vi.waitUntil(() => kit.refreshes === before + 1);
			await vi.advanceTimersByTimeAsync(0);
			appPage.url.pathname = path;
			await vi.advanceTimersByTimeAsync(3_600_000);
			expect(kit.refreshes, String(failing)).toBe(before + 1);
		}
	});

	it('nor does the error page stay that the load after a save of the page itself ends in, but a 404 does', async () => {
		kit.result = { type: 'success', status: 200, location: '' };
		await renderInMain(InPlaceForm, {});
		for (const [failing, loads] of [
			[404, 1],
			[503, 2]
		] as const) {
			kit.failing = failing;
			kit.loaded = () => (kit.failing = undefined);
			const before = kit.refreshes;
			await page.getByRole('button', { name: 'Save' }).click();
			await vi.waitUntil(() => kit.refreshes > before);
			await soon();
			expect([kit.refreshes - before, appPage.error?.status]).toEqual([
				loads,
				loads === 1 ? 404 : undefined
			]);
		}
	});

	it('without an answer it asks again when the connection is back, when the page is seen, and after 5 s', async () => {
		vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
		status = 0;
		loadAgain();
		await vi.waitUntil(() => asked === 1);
		await vi.advanceTimersByTimeAsync(0);
		status = 503;
		dispatchEvent(new Event('online'));
		await vi.waitUntil(() => asked === 2);
		await vi.advanceTimersByTimeAsync(0);
		document.dispatchEvent(new Event('visibilitychange'));
		await vi.waitUntil(() => asked === 3);
		await vi.advanceTimersByTimeAsync(4900);
		expect([asked, kit.refreshes]).toEqual([3, 0]);
		status = 200;
		await vi.advanceTimersByTimeAsync(200);
		expect([asked, kit.refreshes]).toEqual([4, 1]);
	});

	it('a page whose own code changes its state as its data come is loaded once (N4)', async () => {
		kit.loaded = () => (appPage.state = { ...appPage.state, tab: kit.refreshes });
		loadAgain();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await soon();
		expect([asked, kit.refreshes]).toEqual([1, 1]);
		appPage.state = {};
	});

	it('a page that asks for a load each time it has loaded waits ever longer (N4)', async () => {
		vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
		kit.loaded = () => loadAgain();
		loadAgain();
		await vi.waitUntil(() => kit.refreshes === 1);
		await vi.advanceTimersByTimeAsync(400);
		expect(kit.refreshes).toBe(1);
		await vi.advanceTimersByTimeAsync(60_000);
		expect(kit.refreshes).toBeGreaterThan(1);
		expect(kit.refreshes).toBeLessThan(10);
		kit.loaded = () => {};
	});

	it('a page address that a later SvelteKit answers with a page loads once the session answers (N8)', async () => {
		body = '<!doctype html>';
		loadAgain();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		// Another site in the app's place answers everything with its own page.
		session = body;
		loadAgain();
		await vi.waitFor(() => expect(asked).toBe(4));
		await soon();
		expect(kit.refreshes).toBe(1);
	});

	it('is dropped when the person goes to another page', async () => {
		status = 0;
		loadAgain();
		await vi.waitFor(() => expect(asked).toBe(1));
		await soon();
		appPage.url.pathname = '/elsewhere';
		status = 200;
		dispatchEvent(new Event('online'));
		await soon();
		expect([asked, kit.refreshes]).toEqual([1, 0]);
	});

	it('is asked for again while it waits: one load, and it asks at once', async () => {
		status = 0;
		loadAgain();
		await vi.waitFor(() => expect(asked).toBe(1));
		await soon();
		status = 200;
		loadAgain();
		loadAgain();
		await vi.waitFor(() => expect(kit.refreshes).toBeGreaterThan(0));
		await soon();
		expect(kit.refreshes).toBe(1);
	});

	it('waits for an open sheet', async () => {
		const { close } = await openSheet();
		loadAgain();
		await soon();
		expect([asked, kit.refreshes]).toEqual([0, 0]);
		await close();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
	});

	it('does nothing on a page that is a form: what is typed there stays', async () => {
		await renderInMain(FormPageHarness, {});
		loadAgain();
		await soon();
		expect([asked, kit.refreshes]).toEqual([0, 0]);
	});

	it("a sheet's own load does not wait for the sheet, and is dropped with it: the page loads then", async () => {
		const own = vi.fn();
		const { close } = await openSheet();
		loadAgain(own);
		await vi.waitFor(() => expect(own).toHaveBeenCalledOnce());
		expect(kit.refreshes).toBe(0);
		status = 0;
		loadAgain(own);
		await vi.waitFor(() => expect(asked).toBe(2));
		await soon();
		await close();
		status = 200;
		dispatchEvent(new Event('online'));
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		expect(own).toHaveBeenCalledOnce();
	});

	it("a form page's own load is not skipped", async () => {
		const own = vi.fn();
		await renderInMain(FormPageHarness, {});
		loadAgain(own);
		await vi.waitFor(() => expect(own).toHaveBeenCalledOnce());
		expect(kit.refreshes).toBe(0);
	});
});

describe('a button that waits for loadAgain', () => {
	/** Holds the page's data back until the returned function is called. */
	const holdData = () => {
		let come!: () => void;
		kit.loading = new Promise((resolve) => (come = resolve));
		return come;
	};
	/** Whether what `loadAgain` returned has resolved. */
	const waitsFor = (shown: Promise<void>) => {
		const done = vi.fn();
		void shown.then(done);
		return done;
	};

	it('a second tap adds nothing until the page shows the first', async () => {
		kit.result = STORED;
		const come = holdData();
		const screen = await renderInMain(AddDoseHarness, {});
		const give = screen.getByRole('button', { name: 'Give dose' });
		await give.click();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await expect.element(give).toHaveAttribute('aria-busy', 'true');
		await give.click({ force: true });
		await soon();
		expect(kit.submissions).toHaveLength(1);
		come();
		await expect.element(give).not.toHaveAttribute('aria-busy');
		await give.click();
		await vi.waitFor(() => expect(kit.submissions).toHaveLength(2));
	});

	it('is free again after 5 s without an answer, and the page still loads later', async () => {
		vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
		status = 0;
		const done = waitsFor(loadAgain());
		await vi.waitUntil(() => asked === 1);
		await vi.advanceTimersByTimeAsync(4000);
		expect(done).not.toHaveBeenCalled();
		await vi.advanceTimersByTimeAsync(1000);
		expect(done).toHaveBeenCalledOnce();
		expect(kit.refreshes).toBe(0);
		status = 200;
		await vi.advanceTimersByTimeAsync(20_000);
		expect(kit.refreshes).toBe(1);
	});

	it('is free at once where nothing loads: signed out, on a form page, under an open sheet', async () => {
		body = SIGNED_OUT;
		await loadAgain();
		expect([asked, kit.refreshes]).toEqual([1, 0]);
		body = good;
		const { close } = await openSheet();
		await loadAgain();
		expect([asked, kit.refreshes]).toEqual([1, 0]);
		await close();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await renderInMain(FormPageHarness, {});
		await loadAgain();
		expect(kit.refreshes).toBe(1);
	});

	it("waits for a sheet's own load", async () => {
		let come!: () => void;
		const own = vi.fn(() => new Promise<void>((resolve) => (come = resolve)));
		await openSheet();
		const done = waitsFor(loadAgain(own));
		await vi.waitFor(() => expect(own).toHaveBeenCalledOnce());
		await soon();
		expect(done).not.toHaveBeenCalled();
		come();
		await vi.waitFor(() => expect(done).toHaveBeenCalledOnce());
	});
});

describe('a save without an answer (KIT-67)', () => {
	for (const [what, result] of [
		['no answer', LOST],
		[
			'a refusal with 504',
			{ type: 'failure', status: 504, location: '/', data: {} } as ActionResult
		]
	] as const)
		it(`${what}: the list loads when the sheet closes, whatever its alert says by then`, async () => {
			kit.result = result;
			const { save, close } = await openSheet();
			await save();
			await vi.waitFor(() => expect(kit.submissions).toHaveLength(1));
			kit.result = { type: 'error', status: 500, error: { message: 'x' } } as ActionResult;
			await save();
			await vi.waitFor(() => expect(kit.submissions).toHaveLength(2));
			await soon();
			expect(kit.refreshes).toBe(0);
			await close();
			await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		});

	it('a save that failed for sure loads nothing', async () => {
		kit.result = { type: 'error', status: 503, error: { message: 'x' } } as ActionResult;
		const { save, close } = await openSheet();
		await save();
		await expect.element(page.getByRole('alert')).toBeVisible();
		await close();
		await soon();
		expect([asked, kit.refreshes]).toEqual([0, 0]);
	});

	for (const [what, answer] of [
		['without a connection', [0, '']],
		['with a 502 of the edge', [502, '<h1>Bad Gateway</h1>']],
		["with another site's page", [200, '<!doctype html>', '<!doctype html>']],
		['with too many requests', [429, '']],
		['with a request that waited too long', [408, '']],
		[
			'with a list that fails',
			[200, '{"type":"data","nodes":[null,{"type":"error","error":{"status":500,"message":""}}]}']
		],
		[
			'with a list that is refused for now',
			[200, '{"type":"data","nodes":[null,{"type":"error","error":{"status":429,"message":""}}]}']
		]
	] as [string, [number, string, string?]][])
		it(`a stored save ${what} for its list keeps the list and the toast`, async () => {
			kit.result = STORED;
			const { sheet, save } = await openSheet();
			[status, body, session = SESSION] = answer;
			await save();
			await expect.element(sheet).not.toBeInTheDocument();
			await expect.element(page.getByText('Item added')).toBeVisible();
			await vi.waitFor(() => expect(asked).toBeGreaterThan(0));
			await soon();
			expect(kit.refreshes).toBe(0);
			[status, body] = [200, good];
			dispatchEvent(new Event('online'));
			await vi.waitFor(() => expect(kit.refreshes).toBe(1));
			await expect.element(page.getByText('Item added')).toBeVisible();
		});

	it('the toast of a stored save does not wait for the load', async () => {
		kit.result = STORED;
		status = 0;
		saved.options = { message: 'Item added', after: 'stay' };
		const { save, close } = await openSheet();
		await save();
		await expect.element(page.getByText('Item added')).toBeVisible();
		expect(kit.refreshes).toBe(0);
		await close();
		await vi.waitFor(() => expect(asked).toBeGreaterThan(0));
		await soon();
		status = 200;
		dispatchEvent(new Event('online'));
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
	});
});
