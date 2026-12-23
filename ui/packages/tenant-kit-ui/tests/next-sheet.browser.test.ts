import { page, userEvent } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ActionResult } from '$app/forms';
import { toast } from '../src/lib/index.js';
import { kit } from './app/kit.svelte.js';
import LateAnswerHarness from './fixtures/LateAnswerHarness.svelte';
import { late } from './fixtures/late.svelte.js';
import { closeAnyDrawer, renderInMain } from './render.js';

const STORED: ActionResult = { type: 'redirect', status: 303, location: '/items' };
const soon = () => new Promise((resolve) => setTimeout(resolve, 100));
const sheet = (name: string) => page.getByRole('dialog', { name });

/** A tap on the page's link, which a sheet that still closes lies over. */
const tap = (name: string) =>
	(page.getByRole('link', { name, includeHidden: true }).element() as HTMLElement).click();

/** Holds each Back, whose popstate comes later than the call, until the returned function lets it go. */
function holdBack(): { backs: () => number; letGo: () => void } {
	const back = vi.spyOn(history, 'back').mockImplementation(() => {});
	return {
		backs: () => back.mock.calls.length,
		letGo: () => {
			back.mockRestore();
			history.back();
		}
	};
}

beforeEach(async () => {
	kit.reset();
	toast.dismiss();
	late.at = 'list';
	kit.result = STORED;
	vi.stubGlobal('fetch', async () => new Response('{"username":"sam"}', { status: 200 }));
	await renderInMain(LateAnswerHarness, {});
	await page.getByRole('link', { name: 'Add item' }).click();
	await expect.element(sheet('Add item')).toBeVisible();
});
afterEach(async () => {
	vi.restoreAllMocks();
	await closeAnyDrawer();
	vi.unstubAllGlobals();
});

describe('the next sheet, opened while the last one closes', () => {
	for (const [what, close] of [
		['a save', () => sheet('Add item').getByRole('button', { name: 'Add item' }).click()],
		['Escape', () => userEvent.keyboard('{Escape}')]
	] as const) {
		it(`between Back and its popstate, after ${what}: it opens, and closes to the page`, async () => {
			const { backs, letGo } = holdBack();
			await close();
			await vi.waitFor(() => expect(backs()).toBe(1));
			tap('Add user');
			await soon();
			letGo();
			await expect.element(sheet('Add user')).toBeVisible();
			await soon();
			await expect.element(sheet('Add user')).toBeVisible();
			await expect.element(sheet('Add item')).not.toBeInTheDocument();
			await userEvent.keyboard('{Escape}');
			await expect.element(sheet('Add user')).not.toBeInTheDocument();
			await soon();
			expect(page.getByRole('dialog').elements()).toEqual([]);
			await expect.element(page.getByRole('link', { name: 'Add user' })).toHaveFocus();
		});
	}

	it('as soon as the last one has gone: the message of the save does not wait for it', async () => {
		const gone = new Promise<void>((resolve) =>
			addEventListener('popstate', () => (tap('Add user'), resolve()), { once: true })
		);
		await sheet('Add item').getByRole('button', { name: 'Add item' }).click();
		await gone;
		await expect.element(page.getByText('Item added'), { timeout: 1000 }).toBeVisible();
		await expect.element(sheet('Add user')).toBeVisible();
		await soon();
		await expect.element(sheet('Add user')).toBeVisible();
	});

	it('while the list loads after the save: it stays, and the list loads when it closes', async () => {
		let arrive!: () => void;
		kit.loading = new Promise((resolve) => (arrive = resolve));
		kit.loaded = vi.fn();
		await sheet('Add item').getByRole('button', { name: 'Add item' }).click();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await page.getByRole('link', { name: 'Add user' }).click();
		await expect.element(sheet('Add user')).toBeVisible();
		arrive();
		await soon();
		await expect.element(sheet('Add user')).toBeVisible();
		expect(kit.loaded).not.toHaveBeenCalled();
		await userEvent.keyboard('{Escape}');
		await vi.waitFor(() => expect(kit.loaded).toHaveBeenCalledOnce());
	});
});
