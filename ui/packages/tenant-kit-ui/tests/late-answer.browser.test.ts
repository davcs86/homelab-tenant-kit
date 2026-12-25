import { page, userEvent } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ActionResult } from '$app/forms';
import { SENTENCES, loadAgain, toast, type SavedOptions } from '../src/lib/index.js';
import { kit, page as appPage, refreshAll } from './app/kit.svelte.js';
import LateAnswerHarness from './fixtures/LateAnswerHarness.svelte';
import { late } from './fixtures/late.svelte.js';
import { saved } from './fixtures/saved-options.js';
import { closeAnyDrawer, renderInMain } from './render.js';

const STORED = { type: 'success', status: 200, location: '/users/new' } as ActionResult;
const TO_LIST: ActionResult = { type: 'redirect', status: 303, location: '/users' };
const REFUSED = {
	type: 'failure',
	status: 400,
	data: { message: 'Taken' },
	location: '/users/new'
} as ActionResult;
const refusal = (status: number) => ({ ...REFUSED, status }) as ActionResult;
const GONE = { type: 'error', status: 404, error: { status: 404, message: 'x' } } as ActionResult;
const DOWN = { type: 'error', status: 500, error: { status: 500, message: 'x' } } as ActionResult;
const LOST = { type: 'error', error: { status: 500, message: 'x' } } as ActionResult;

const home = appPage.url.pathname;
const soon = () => new Promise((resolve) => setTimeout(resolve, 60));

/** Holds the answers back until the returned function is called. */
function hold(): () => void {
	let answer!: () => void;
	kit.held = new Promise((resolve) => (answer = resolve));
	return answer;
}

beforeEach(() => {
	kit.reset();
	toast.dismiss();
	late.at = 'form';
	late.reset = false;
	late.stored = { name: 'Sam', kind: 'a', daily: false };
	vi.stubGlobal('fetch', async () => new Response('{"username":"sam"}', { status: 200 }));
});
afterEach(async () => {
	await closeAnyDrawer();
	saved.options = 'Item added';
	appPage.url.pathname = home;
	vi.unstubAllGlobals();
});

const list = () => (late.at = 'list');

describe('an answer that comes after the person has left', () => {
	/** Presses Add user on the form page, and leaves for the list while it runs. */
	async function leaveWhileSaving(result: ActionResult, load?: Promise<void>) {
		kit.result = result;
		const answer = hold();
		await renderInMain(LateAnswerHarness, {});
		await page.getByRole('button', { name: 'Add user' }).click();
		await vi.waitFor(() => expect(kit.submissions).toHaveLength(1));
		const left = kit.leave('/list', list, load);
		if (!load) await left;
		return answer;
	}

	for (const [what, result, words] of [
		['a save', STORED, 'User added'],
		['a save that redirects', TO_LIST, 'User added'],
		['a refusal', REFUSED, `Couldn’t save. ${SENTENCES.notAccepted}`],
		['a refusal with 503', refusal(503), `Couldn’t save. ${SENTENCES.notSavedServerError}`],
		['a refusal with 504', refusal(504), SENTENCES.noAnswer],
		['a record that is gone', GONE, SENTENCES.deletedElsewhere],
		['a server error', DOWN, `Couldn’t save. ${SENTENCES.notSavedServerError}`],
		['a lost answer', LOST, SENTENCES.noAnswer]
	] as const) {
		it(`${what} moves nobody, and a toast says what became of it`, async () => {
			const answer = await leaveWhileSaving(result);
			answer();
			await expect.element(page.getByText(words)).toBeVisible();
			await soon();
			expect(kit.gotos).toEqual([]);
			expect(kit.errors).toEqual([]);
			expect(appPage.form).toBeNull();
			await expect.element(page.getByRole('heading', { name: 'Users' })).toBeVisible();
			// The page they are on now may be the list that shows it.
			const nothingNew = words.startsWith('Couldn’t save.');
			expect(kit.refreshes).toBe(nothingNew ? 0 : 1);
		});
	}

	it('to a page that is still on its way: the answer waits, and does not call them back', async () => {
		let arrive!: () => void;
		const load = new Promise<void>((resolve) => (arrive = resolve));
		const answer = await leaveWhileSaving(TO_LIST, load);
		answer();
		await soon();
		expect(kit.gotos).toEqual([]);
		arrive();
		await expect.element(page.getByText('User added')).toBeVisible();
		await expect.element(page.getByRole('heading', { name: 'Users' })).toBeVisible();
		expect(kit.gotos).toEqual([]);
	});

	it('the same page for another record counts as another page', async () => {
		kit.result = TO_LIST;
		const answer = hold();
		await renderInMain(LateAnswerHarness, {});
		await page.getByRole('button', { name: 'Add user' }).click();
		await kit.leave('/another');
		answer();
		await expect.element(page.getByText('User added')).toBeVisible();
		await soon();
		expect(kit.gotos).toEqual([]);
	});

	it('a session that had ended is said, with Sign in, and takes nobody to the login page', async () => {
		const answer = await leaveWhileSaving({ type: 'redirect', status: 303, location: '/login' });
		answer();
		await expect.element(page.getByText(`Couldn’t save. ${SENTENCES.signedOut}`)).toBeVisible();
		await expect.element(page.getByRole('link', { name: 'Sign in' })).toBeVisible();
		expect(kit.gotos).toEqual([]);
	});

	it('Undo goes to the page the save was made on', async () => {
		saved.options = { message: 'Item added', undo: { action: '?/remove' } } as SavedOptions;
		kit.result = STORED;
		late.at = 'list';
		appPage.url.pathname = '/items';
		const answer = hold();
		const posts: string[] = [];
		vi.stubGlobal('fetch', async (input: string, init?: RequestInit) => {
			if (init?.method === 'POST') posts.push(new URL(input, location.href).pathname);
			return new Response('{"type":"success","status":200}', { status: 200 });
		});
		await renderInMain(LateAnswerHarness, {});
		await page.getByRole('link', { name: 'Add item' }).click();
		await page.getByRole('dialog').getByRole('button', { name: 'Add item' }).click();
		await kit.leave('/elsewhere');
		answer();
		await page.getByRole('button', { name: 'Undo' }).click();
		await vi.waitFor(() => expect(posts).toEqual(['/items']));
	});

	it('a sheet closed while it saves: the page stays, and the sheet opened since keeps what is typed', async () => {
		late.at = 'list';
		kit.result = STORED;
		const answer = hold();
		await renderInMain(LateAnswerHarness, {});
		const sheet = page.getByRole('dialog', { name: 'Add item' });
		await page.getByRole('link', { name: 'Add item' }).click();
		await sheet.getByRole('button', { name: 'Add item' }).click();
		await vi.waitFor(() => expect(kit.submissions).toHaveLength(1));
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();
		await page.getByRole('link', { name: 'Add item' }).click();
		await sheet.getByLabelText('Name').fill('the next one');
		answer();
		await expect.element(page.getByText('Item added')).toBeVisible();
		await soon();
		await expect.element(sheet.getByLabelText('Name')).toHaveValue('the next one');
		expect(kit.gotos).toEqual([]);
		// The list loads once no sheet lies over it.
		expect(kit.refreshes).toBe(0);
		await userEvent.keyboard('{Escape}');
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
	});

	it("a page's answer leaves the sheet opened over it alone, and is applied when it closes", async () => {
		kit.result = TO_LIST;
		const answer = hold();
		await renderInMain(LateAnswerHarness, {});
		await page.getByRole('button', { name: 'Add user' }).click();
		await page.getByRole('link', { name: 'Add item' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add item' });
		await sheet.getByLabelText('Name').fill('half typed');
		answer();
		await expect.element(page.getByText('User added')).toBeVisible();
		await soon();
		await expect.element(sheet.getByLabelText('Name')).toHaveValue('half typed');
		expect(kit.gotos).toEqual([]);
		await userEvent.keyboard('{Escape}');
		await vi.waitFor(() => expect(kit.gotos).toEqual(['/users']));
	});
});

describe('what is typed while a save runs', () => {
	it('stays when the answer and the load write the stored values, and the page has it too', async () => {
		late.at = 'own';
		kit.result = STORED;
		kit.loaded = () => (late.stored = { name: 'SAM', kind: 'a', daily: false });
		const answer = hold();
		await renderInMain(LateAnswerHarness, {});
		const name = page.getByLabelText('Name');
		await name.fill('sam');
		await page.getByRole('button', { name: 'Save' }).click();
		await vi.waitFor(() => expect(kit.submissions).toHaveLength(1));
		await name.fill('sam the second');
		(name.element() as HTMLInputElement).setSelectionRange(3, 3);
		await userEvent.keyboard('!');
		answer();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await soon();
		await expect.element(name).toHaveValue('sam! the second');
		await expect.element(page.getByText('Named sam! the second')).toBeVisible();
		await expect.element(name).toHaveFocus();
		expect((name.element() as HTMLInputElement).selectionStart).toBe(4);
	});

	it('what was sent takes the stored words: only what came after stays, also when the form is reset', async () => {
		late.at = 'own';
		late.reset = true;
		kit.result = STORED;
		kit.loaded = () => (late.stored = { name: 'Samuel', kind: 'a', daily: false });
		const answer = hold();
		await renderInMain(LateAnswerHarness, {});
		await page.getByLabelText('Name').fill('samuel');
		await page.getByRole('button', { name: 'Save' }).click();
		await vi.waitFor(() => expect(kit.submissions).toHaveLength(1));
		await page.getByLabelText('Kind').selectOptions('b');
		await page.getByLabelText('Daily').click();
		answer();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await soon();
		await expect.element(page.getByLabelText('Name')).toHaveValue('Samuel');
		await expect.element(page.getByLabelText('Kind')).toHaveValue('b');
		await expect.element(page.getByLabelText('Daily')).toBeChecked();
	});

	it("stays when a load of the app's own, which a sheet stopped, comes once the sheet has closed", async () => {
		late.at = 'own';
		kit.loaded = () => (late.stored = { name: 'Samuel', kind: 'c', daily: true });
		let arrive!: () => void;
		kit.loading = new Promise((resolve) => (arrive = resolve));
		await renderInMain(LateAnswerHarness, {});
		void refreshAll();
		await page.getByLabelText('Name').fill('sam the second');
		await page.getByLabelText('Kind').selectOptions('b');
		await page.getByRole('link', { name: 'Add item' }).click();
		await expect.element(page.getByRole('dialog', { name: 'Add item' })).toBeVisible();
		arrive();
		await soon();
		const daily = page.getByLabelText('Daily', { exact: true });
		await expect.element(daily).not.toBeChecked();
		await userEvent.keyboard('{Escape}');
		// Nobody had touched it: the load has come.
		await expect.element(daily).toBeChecked();
		const named = document.querySelector<HTMLInputElement>('input[name="name"]')!;
		expect(named.value).toBe('sam the second');
		expect(document.querySelector<HTMLSelectElement>('select')!.value).toBe('b');
	});

	it('stays in a sheet that is kept for the next one', async () => {
		late.at = 'list';
		saved.options = { message: 'Item added', after: 'stay' };
		kit.result = STORED;
		const answer = hold();
		await renderInMain(LateAnswerHarness, {});
		await page.getByRole('link', { name: 'Add item' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add item' });
		await sheet.getByLabelText('Name').fill('one');
		await sheet.getByRole('button', { name: 'Add item' }).click();
		await vi.waitFor(() => expect(kit.submissions).toHaveLength(1));
		await sheet.getByLabelText('Name').fill('two');
		answer();
		await expect.element(page.getByText('Item added')).toBeVisible();
		await soon();
		await expect.element(sheet.getByLabelText('Name')).toHaveValue('two');
	});

	it('nothing typed since: the kept sheet is empty for the next one', async () => {
		late.at = 'list';
		saved.options = { message: 'Item added', after: 'stay' };
		kit.result = STORED;
		await renderInMain(LateAnswerHarness, {});
		await page.getByRole('link', { name: 'Add item' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add item' });
		await sheet.getByLabelText('Name').fill('one');
		await sheet.getByRole('button', { name: 'Add item' }).click();
		await expect.element(page.getByText('Item added')).toBeVisible();
		await soon();
		await expect.element(sheet.getByLabelText('Name')).toHaveValue('');
	});

	it('a refusal words what was sent anew, and leaves what came after', async () => {
		late.at = 'own';
		kit.result = { ...REFUSED, data: { name: 'sam' } } as ActionResult;
		await renderInMain(LateAnswerHarness, {});
		const name = page.getByLabelText('Name');
		await name.fill('  sam  ');
		await page.getByRole('button', { name: 'Save' }).click();
		await expect.element(name).toHaveValue('sam');
		const answer = hold();
		kit.result = { ...REFUSED, data: { name: 'sam again' } } as ActionResult;
		await page.getByRole('button', { name: 'Save' }).click();
		await vi.waitFor(() => expect(kit.submissions).toHaveLength(2));
		await name.fill('somebody else');
		answer();
		await expect
			.element(page.getByRole('button', { name: 'Save' }))
			.not.toHaveAttribute('aria-busy');
		await expect.element(name).toHaveValue('somebody else');
	});

	it('what is still on its way stays through a load of the page, since it may be refused', async () => {
		late.at = 'own';
		kit.loaded = () => (late.stored = { name: 'SAM', kind: 'a', daily: false });
		const answer = hold();
		kit.result = DOWN;
		await renderInMain(LateAnswerHarness, {});
		await page.getByLabelText('Name').fill('on its way');
		await page.getByRole('button', { name: 'Save' }).click();
		await vi.waitFor(() => expect(kit.submissions).toHaveLength(1));
		loadAgain();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await soon();
		await expect.element(page.getByLabelText('Name')).toHaveValue('on its way');
		answer();
	});

	it('a field that the page itself has filled since is left to the page', async () => {
		late.at = 'own';
		await renderInMain(LateAnswerHarness, {});
		const name = page.getByLabelText('Name');
		await name.fill('typed');
		late.stored = { name: 'Chosen', kind: 'a', daily: false };
		await expect.element(name).toHaveValue('Chosen');
		kit.loaded = () => (late.stored = { name: 'Loaded', kind: 'a', daily: false });
		loadAgain();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await soon();
		await expect.element(name).toHaveValue('Loaded');
	});

	it('on the page under a sheet, a filter half typed stays when the save loads the list', async () => {
		late.at = 'own';
		kit.result = STORED;
		kit.loaded = () => (late.stored = { name: 'SAM', kind: 'a', daily: false });
		await renderInMain(LateAnswerHarness, {});
		await page.getByLabelText('Name').fill('not saved yet');
		await page.getByRole('link', { name: 'Add item' }).click();
		await page.getByRole('dialog').getByRole('button', { name: 'Add item' }).click();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await soon();
		await expect.element(page.getByLabelText('Name')).toHaveValue('not saved yet');
	});
});
