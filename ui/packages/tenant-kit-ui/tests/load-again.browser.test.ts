import { page, userEvent } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ActionResult } from '$app/forms';
import { loadAgain, toast } from '../src/lib/index.js';
import { kit, page as appPage } from './app/kit.svelte.js';
import FormPageHarness from './fixtures/FormPageHarness.svelte';
import SavedAsHarness from './fixtures/SavedAsHarness.svelte';
import { saved } from './fixtures/saved-options.js';
import { closeAnyDrawer, renderInMain } from './render.js';

const LOST = { type: 'error', error: { status: 500, message: 'x' } } as ActionResult;
const STORED = { type: 'success', status: 200, location: '/' } as ActionResult;

/** What GET /api/session answers, and how often it was asked; 0 is no answer. */
let status = 200;
let asked = 0;

const home = appPage.url.pathname;

beforeEach(() => {
	kit.reset();
	toast.dismiss();
	status = 200;
	asked = 0;
	vi.stubGlobal('fetch', async () => {
		asked++;
		if (status === 0) throw new TypeError('Failed to fetch');
		return new Response(status === 200 ? '{"username":"sam"}' : null, { status });
	});
});
afterEach(async () => {
	await closeAnyDrawer();
	// Ends a question that is still asked.
	status = 401;
	dispatchEvent(new Event('online'));
	await vi.waitFor(() => expect(asked).toBeGreaterThan(0)).catch(() => {});
	saved.options = 'Item added';
	appPage.url.pathname = home;
	vi.useRealTimers();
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
	it('loads the page once somebody is signed in', async () => {
		loadAgain();
		expect(kit.refreshes).toBe(0);
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		expect(asked).toBe(1);
	});

	it('nobody signed in ends the asking', async () => {
		status = 401;
		loadAgain();
		await vi.waitFor(() => expect(asked).toBe(1));
		await soon();
		dispatchEvent(new Event('online'));
		await soon();
		expect([asked, kit.refreshes]).toEqual([1, 0]);
	});

	it('without an answer it asks again when the connection is back, when the page is seen, and after 5 s', async () => {
		vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
		status = 0;
		loadAgain();
		await vi.waitUntil(() => asked === 1);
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
