import { page, userEvent } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ActionResult } from '$app/forms';
import { SENTENCES, toast } from '../src/lib/index.js';
import { kit } from './app/kit.svelte.js';
import DrawerHarness from './fixtures/DrawerHarness.svelte';
import OneTapHarness from './fixtures/OneTapHarness.svelte';
import { closeAnyDrawer, renderInMain } from './render.js';

const STORED: ActionResult = { type: 'redirect', status: 303, location: '/entries' };
const LOST = { type: 'error', error: { status: 500, message: '' } } as ActionResult;
const REFUSED: ActionResult = { type: 'failure', status: 400, data: {}, location: '' };

const sheet = page.getByRole('dialog', { name: 'Add user' });
const title = sheet.getByRole('textbox', { name: 'Title' });
const keys = () => kit.submissions.map((sent) => String(sent['idempotency-key']));

beforeEach(() => {
	kit.reset();
	kit.result = STORED;
	toast.dismiss();
	vi.stubGlobal('fetch', async () => Response.json({ username: 'sam' }));
});
afterEach(async () => {
	await closeAnyDrawer();
	vi.unstubAllGlobals();
});

describe('the key of a form belongs to one opening of it', () => {
	const open = async () => {
		await page.getByRole('link', { name: 'Add user' }).click();
		await expect.element(sheet).toBeVisible();
	};
	const save = async (result: ActionResult) => {
		kit.result = result;
		const { length } = kit.submissions;
		await sheet.getByRole('button', { name: 'Save' }).click();
		await vi.waitFor(() => expect(kit.submissions).toHaveLength(length + 1));
	};
	const told = (words: string) => expect.element(sheet.getByRole('alert')).toHaveTextContent(words);

	beforeEach(async () => {
		await renderInMain(DrawerHarness, { href: '/entries/new' });
		await open();
	});

	it('the same entry twice in a row, before the list has loaded again: two keys', async () => {
		kit.loading = new Promise(() => {});
		for (const _ of [1, 2]) {
			await expect.element(sheet).toBeVisible();
			await title.fill('Glass of water');
			await save(STORED);
			await expect.element(sheet).not.toBeInTheDocument();
			if (_ === 1) await open();
		}
		expect(new Set([...keys(), 'from-the-page']).size).toBe(3);
		for (const key of keys()) expect(key).toMatch(/^[A-Za-z0-9_-]{22,64}$/);
	});

	it('Forward to the sheet of a stored entry: a new key', async () => {
		await save(STORED);
		await expect.element(sheet).not.toBeInTheDocument();
		history.forward();
		await expect.element(sheet).toBeVisible();
		await save(STORED);
		expect(keys()[1]).not.toBe(keys()[0]);
	});

	it('kept until the save is stored: after no answer, and after a refusal', async () => {
		await title.fill('Dose 5 mg');
		await save(LOST);
		await told(SENTENCES.noAnswer);
		await save(REFUSED);
		await save(STORED);
		await expect.element(sheet).not.toBeInTheDocument();
		expect(new Set(keys()).size).toBe(1);
	});

	it('other values after no answer: the same key, and the sheet says that the first ones are saved', async () => {
		await title.fill('Dose 5 mg');
		await save(LOST);
		await told(SENTENCES.noAnswer);
		await title.fill('Dose 7.5 mg');
		await save({
			type: 'error',
			status: 409,
			error: { status: 409, message: SENTENCES.alreadySaved }
		});
		await told(`Couldn’t save. ${SENTENCES.alreadySaved}`);
		await expect.element(title).toHaveValue('Dose 7.5 mg');
		expect(keys()[1]).toBe(keys()[0]);
	});

	it('closed after no answer and opened again: a new entry, a new key', async () => {
		await save(LOST);
		await told(SENTENCES.noAnswer);
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();
		await open();
		await save(STORED);
		expect(keys()[1]).not.toBe(keys()[0]);
	});

	it('over plain http, where crypto has no randomUUID', async () => {
		vi.stubGlobal('crypto', { getRandomValues: crypto.getRandomValues.bind(crypto) });
		await save(STORED);
		expect(keys()[0]).toMatch(/^[A-Za-z0-9_-]{22,64}$/);
		expect(keys()[0]).not.toBe('from-the-page');
	});
});

describe('a button that adds something at once', () => {
	it('has a new key once its press is stored, or once the page shows what is stored', async () => {
		const screen = await renderInMain(OneTapHarness, { given: 'load-1' });
		const press = async (result: ActionResult) => {
			kit.result = result;
			const { length } = kit.submissions;
			await screen.getByRole('button', { name: 'Add a glass' }).click();
			await vi.waitFor(() => expect(kit.submissions).toHaveLength(length + 1));
			await new Promise((resolve) => setTimeout(resolve, 20));
		};
		await press(STORED);
		await press(LOST);
		await press(LOST);
		await screen.rerender({ given: 'load-2' });
		await press(STORED);
		const [first, lost, again, meant] = keys();
		expect(lost).not.toBe(first);
		expect(again).toBe(lost);
		expect(meant).not.toBe(again);
	});
});
