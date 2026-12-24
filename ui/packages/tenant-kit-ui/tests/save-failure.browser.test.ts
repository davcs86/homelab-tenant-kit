import { page } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ActionResult } from '$app/forms';
import {
	AccessTokensScreen,
	AccountScreen,
	SENTENCES,
	UsersScreen,
	postAction,
	saveFailure,
	toast
} from '../src/lib/index.js';
import { kit, page as appPage } from './app/kit.svelte.js';
import { expectNoAxeViolations } from './axe.js';
import FormPageHarness from './fixtures/FormPageHarness.svelte';
import SavedAsHarness from './fixtures/SavedAsHarness.svelte';
import { saved } from './fixtures/saved-options.js';
import { closeAnyDrawer, renderInMain } from './render.js';

const LOGIN = { type: 'redirect', status: 303, location: '/login' } as ActionResult;
const SAVED = { type: 'redirect', status: 303, location: '/items' } as ActionResult;
/** As the kit's sessionHandle answers. */
const SOMEONE_ELSE = {
	type: 'error',
	status: 409,
	error: { status: 409, message: SENTENCES.someoneElse }
} as ActionResult;
const SIGNED_OUT = `Couldn’t save. ${SENTENCES.signedOut}`;

/** Gives every request the same answer, and keeps the addresses of the posts. */
function session(answer: Response) {
	const asked: string[] = [];
	vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
		if (init?.method === 'POST') asked.push(url);
		return answer.clone();
	});
	return asked;
}

async function openSheet() {
	const screen = await renderInMain(SavedAsHarness, {});
	await screen.getByRole('link', { name: 'Add item' }).click();
	const sheet = page.getByRole('dialog', { name: 'Add item' });
	await sheet.getByRole('textbox', { name: 'Name' }).fill('lamp');
	return { sheet, save: () => sheet.getByRole('button', { name: 'Add item' }).click() };
}

beforeEach(() => {
	kit.reset();
	toast.dismiss();
	appPage.data = { user: { username: 'sam' } };
});
afterEach(async () => {
	await closeAnyDrawer();
	saved.options = 'Item added';
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

describe('saveFailure (KIT-66)', () => {
	const error = (status: number | undefined, carried = status ?? 500) =>
		({ type: 'error', status, error: { status: carried, message: 'x' } }) as ActionResult;

	it('says nothing for a save or a refusal', () => {
		for (const result of [
			{ type: 'success', status: 200, location: '/' },
			{ type: 'failure', status: 400, location: '/' },
			{ type: 'failure', status: 401, location: '/' },
			{ type: 'failure', status: 409, location: '/' },
			SAVED,
			{ type: 'redirect', status: 303, location: '/items?next=/login' }
		] as ActionResult[])
			expect(saveFailure(result, true)).toBeUndefined();
	});

	it('a redirect to Sign in and a 401 are never a save: it offers Sign in', () => {
		for (const result of [
			LOGIN,
			{ type: 'redirect', status: 303, location: '/login?next=%2Fitems' },
			{ type: 'redirect', status: 303, location: `${location.origin}/login` },
			error(401),
			error(undefined, 401)
		] as ActionResult[])
			for (const online of [true, false])
				expect(saveFailure(result, online)).toEqual({
					outcome: 'signed-out',
					title: 'Couldn’t save.',
					sentence: SENTENCES.signedOut,
					offer: 'sign-in'
				});
	});

	it("a redirect that the browser followed is not the action's, so nothing was saved", () => {
		// SvelteKit gives the address where it ended, in full; an action's own redirect is a path.
		const followed = (location: string) => ({ type: 'redirect', status: 303, location }) as const;
		expect(saveFailure(followed(`${location.origin}/gate?rd=x`), true)).toEqual({
			outcome: 'server-error',
			title: 'Couldn’t save.',
			sentence: SENTENCES.notSavedServerError
		});
		expect(saveFailure(followed('https://sso.example.com/authorize'), true)).toBeUndefined();
	});

	it('without a connection as the button was pressed, nothing was saved', () => {
		expect(saveFailure(error(undefined), false)).toEqual({
			outcome: 'offline',
			title: 'Couldn’t save.',
			sentence: SENTENCES.notSavedOffline
		});
	});

	it('a lost answer says that nobody can tell (KIT-67)', () => {
		for (const [result, online] of [
			[error(undefined), true],
			[error(504), true],
			[error(504), false],
			[error(undefined, 502), true],
			// The press before it, with the same key, still runs and may be stored.
			[error(423), true],
			[error(undefined, 423), true],
			[error(undefined, 504), false]
		] as [ActionResult, boolean][]) {
			const failure = saveFailure(result, online)!;
			expect(failure.outcome).toBe('no-answer');
			expect(`${failure.title} ${failure.sentence}`).toBe(SENTENCES.noAnswer);
			expect(failure.offer).toBeUndefined();
		}
	});

	it('a 409 keeps its own sentence: it was saved before, or it conflicts', () => {
		for (const sentence of [SENTENCES.alreadySaved, 'That is not possible for this account']) {
			const result = { type: 'error', status: 409, error: { status: 409, message: sentence } };
			expect(saveFailure(result as ActionResult, true)).toEqual({
				outcome: 'conflict',
				title: 'Couldn’t save.',
				sentence
			});
		}
	});

	it("a proxy's 409 has no sentence for a person (N7)", () => {
		for (const message of ['Conflict', 'upstream conflict 0x1f']) {
			const result = { type: 'error', error: { status: 409, message } } as ActionResult;
			expect(saveFailure(result, true)).toEqual({
				outcome: 'server-error',
				title: 'Couldn’t save.',
				sentence: SENTENCES.notSavedServerError
			});
		}
	});

	const refusal = (status: number) => ({ type: 'failure', status, location: '/' }) as ActionResult;

	it('a refusal (fail) with a status of the server is a failure like any other', () => {
		expect(saveFailure(refusal(500), true)?.outcome).toBe('server-error');
		expect(saveFailure(refusal(503), true)?.outcome).toBe('server-error');
		expect(saveFailure(refusal(504), true)?.outcome).toBe('no-answer');
		for (const result of [refusal(429), error(429)])
			expect(saveFailure(result, true)).toEqual({
				outcome: 'too-many-attempts',
				title: 'Couldn’t save.',
				sentence: SENTENCES.tooManyAttempts
			});
	});

	it('an answer that nothing was saved says so', () => {
		for (const result of [error(500), error(503), error(undefined, 503), error(403)])
			for (const online of [true, false])
				expect(saveFailure(result, online)).toEqual({
					outcome: 'server-error',
					title: 'Couldn’t save.',
					sentence: SENTENCES.notSavedServerError
				});
	});
});

describe('a save after the session ended (KIT-66)', () => {
	it('keeps the sheet and every value, says so and offers Sign in in a new tab', async () => {
		kit.result = LOGIN;
		const { sheet, save } = await openSheet();
		await save();
		const alert = sheet.getByRole('alert');
		await expect.element(alert).toHaveTextContent(`${SIGNED_OUT} Sign in`);
		const link = alert.getByRole('link', { name: 'Sign in' });
		await expect.element(link).toHaveAttribute('href', '/login');
		await expect.element(link).toHaveAttribute('target', '_blank');
		const words = alert.element().querySelector('[data-slot="alert-description"]')!;
		const below = words.getBoundingClientRect().bottom;
		expect(link.element().getBoundingClientRect().top - below).toBeCloseTo(12, 0);
		await expect.element(sheet.getByRole('textbox', { name: 'Name' })).toHaveValue('lamp');
		expect(document.querySelector('[data-sonner-toast]')).toBeNull();
		expect(kit.gotos).toEqual([]);
		await expectNoAxeViolations('component');
	});

	it('the next Save goes out as the same person, whose sign-in the server checks', async () => {
		appPage.data = { user: { username: 'sam' }, tenantkitPerson: 'mark-1' };
		kit.result = LOGIN;
		const { sheet, save } = await openSheet();
		await save();
		const alert = sheet.getByRole('alert');
		await expect.element(alert).toHaveTextContent(`${SIGNED_OUT} Sign in`);
		kit.result = SAVED;
		await save();
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(page.getByText('Item added')).toBeVisible();
		expect(kit.submissions).toEqual([{ name: 'lamp' }, { name: 'lamp' }]);
		expect(kit.queries).toEqual(Array(2).fill('?/create&tk-person=mark-1'));
	});

	it("somebody else: the server's refusal is told with Reload, and every value stays", async () => {
		kit.result = SOMEONE_ELSE;
		const { sheet, save } = await openSheet();
		await save();
		const alert = sheet.getByRole('alert');
		await expect
			.element(alert)
			.toHaveTextContent('Couldn’t save. Someone else is signed in on this device. Reload');
		await expect.element(alert.getByRole('button', { name: 'Reload' })).toBeVisible();
		await expect.element(sheet.getByRole('textbox', { name: 'Name' })).toHaveValue('lamp');
		await expectNoAxeViolations('component');
	});

	it("the page's own data does not replace the mark, and without one nothing is added", async () => {
		appPage.data = { user: { username: 'riley' } };
		const { save } = await openSheet();
		await save();
		await vi.waitFor(() => expect(kit.queries).toEqual(['?/create']));
	});

	it("the mark takes the place of one in the page's own address, and is sent once (N9)", async () => {
		const asked = session(Response.json(SAVED));
		const actions = ['?/a&tk-person=old&q=1', '/items?tk-person=old', '/items?q=a?b', '/items'];
		appPage.data = { tenantkitPerson: 'new' };
		for (const action of actions) await postAction(action);
		appPage.data = {};
		for (const action of actions) await postAction(action);
		expect(asked).toEqual([
			'?/a&q=1&tk-person=new',
			'/items?tk-person=new',
			'/items?q=a?b&tk-person=new',
			'/items?tk-person=new',
			'?/a&q=1',
			'/items',
			'/items?q=a?b',
			'/items'
		]);
	});

	it('a form open as a page tells it above the form', async () => {
		kit.result = LOGIN;
		const screen = await renderInMain(FormPageHarness, {});
		await screen.getByRole('textbox', { name: 'Username' }).fill('ada');
		await screen.getByRole('button', { name: 'Add user' }).click();
		await expect.element(screen.getByRole('alert')).toHaveTextContent(`${SIGNED_OUT} Sign in`);
		await expect.element(screen.getByRole('textbox', { name: 'Username' })).toHaveValue('ada');
		expect(kit.gotos).toEqual([]);
	});

	it('an Undo that failed so offers Sign in instead of Try again', async () => {
		kit.result = SAVED;
		saved.options = { message: 'Item added', undo: { action: '?/remove', data: { id: 'i-7' } } };
		session(Response.json({ type: 'redirect', status: 303, location: '/login' }));
		const { save } = await openSheet();
		await save();
		await page.getByRole('button', { name: 'Undo' }).click();
		const failed = page.getByRole('alert').filter({ hasText: SENTENCES.signedOut });
		await expect.element(failed).toHaveTextContent(`${SIGNED_OUT} Sign in`);
		await expect
			.element(failed.getByRole('link', { name: 'Sign in' }))
			.toHaveAttribute('target', '_blank');
		await expect.element(page.getByRole('button', { name: 'Try again' })).not.toBeInTheDocument();
		await expect.element(page.getByText('Undone')).not.toBeInTheDocument();
		// Nor does the page load, whose data would be the Sign in page.
		expect(kit.refreshes).toBe(0);
	});

	it("an Undo and a page's own action carry the mark too; somebody else gets no Try again", async () => {
		appPage.data = { tenantkitPerson: 'mark-1' };
		kit.result = SAVED;
		saved.options = { message: 'Item added', undo: { action: '?/remove', data: { id: 'i-7' } } };
		const asked = session(Response.json(SOMEONE_ELSE, { status: 409 }));
		const { save } = await openSheet();
		await save();
		await page.getByRole('button', { name: 'Undo' }).click();
		const failed = page.getByRole('alert').filter({ hasText: SENTENCES.someoneElse });
		await expect.element(failed).toBeVisible();
		await expect.element(failed.getByRole('button', { name: 'Reload' })).toBeVisible();
		await expect.element(page.getByRole('button', { name: 'Try again' })).not.toBeInTheDocument();
		const result = await postAction('/account', { id: 'i-7' });
		expect(saveFailure(result, true)?.outcome).toBe('someone-else');
		expect(asked).toEqual(['?/remove&tk-person=mark-1', '/account?tk-person=mark-1']);
	});
});

describe('a list in what a page posts', () => {
	const posts: [string, FormDataEntryValue][][] = [];
	const items = { id: 'i-7', content: ['a', 'b, c'], none: [] };
	const sent = [
		['id', 'i-7'],
		['content', 'a'],
		['content', 'b, c']
	];
	beforeEach(() => {
		posts.length = 0;
		vi.stubGlobal('fetch', async (_: string, init?: RequestInit) => {
			if (init?.body instanceof FormData) posts.push([...init.body]);
			return Response.json(SAVED);
		});
	});

	it('is one value for each of its entries, as a form sends it', async () => {
		await postAction('?/restore', items);
		expect(posts).toEqual([sent]);
	});

	it('is so in an Undo too', async () => {
		kit.result = SAVED;
		saved.options = { message: 'Item removed', undo: { action: '?/restore', data: items } };
		const { save } = await openSheet();
		await save();
		await page.getByRole('button', { name: 'Undo' }).click();
		await vi.waitFor(() => expect(posts).toEqual([sent]));
	});
});

describe("the answer to a page's own action and to an Undo", () => {
	/** An answer that breaks off after its headers. */
	const cut = () =>
		new Response(new ReadableStream({ start: (body) => body.error(new TypeError('cut')) }));
	const undo = async (answer: () => Response) => {
		vi.stubGlobal('fetch', async () => answer());
		kit.result = SAVED;
		saved.options = { message: 'Item added', undo: { action: '?/remove', data: { id: 'i-7' } } };
		const { save } = await openSheet();
		await save();
		await page.getByRole('button', { name: 'Undo' }).click();
	};

	it("cut after its headers, or not the app's: nobody can tell whether it is stored (N2)", async () => {
		for (const answer of [
			cut,
			() => new Response('<!doctype html><h1>Sign in to the network</h1>'),
			() => new Response(null, { status: 204 })
		]) {
			vi.stubGlobal('fetch', async () => answer());
			expect(saveFailure(await postAction('?/disable'), true)?.outcome).toBe('no-answer');
		}
		vi.stubGlobal('fetch', async () => new Response('<h1>Forbidden</h1>', { status: 403 }));
		expect(saveFailure(await postAction('?/disable'), true)?.outcome).toBe('server-error');
	});

	it('an Undo cut after its headers offers no Try again, which could add the entry twice (N2)', async () => {
		await undo(cut);
		await expect.element(page.getByRole('alert')).toHaveTextContent(SENTENCES.noAnswer);
		await expect.element(page.getByRole('button', { name: 'Try again' })).not.toBeInTheDocument();
	});

	it("an Undo refused with 409 is told in the app's own words (N6)", async () => {
		await undo(() =>
			Response.json(
				{ type: 'failure', status: 409, data: { message: 'The name is taken by now' } },
				{ status: 409 }
			)
		);
		await expect
			.element(page.getByRole('alert'))
			.toHaveTextContent('Couldn’t save. The name is taken by now Try again');
	});
});

describe('the screens draw what saveFailure returned, with Sign in (KIT-66)', () => {
	const failure = saveFailure(LOGIN, true);
	const user = { id: '1', username: 'ada', roles: [], disabled: false };
	const none = () => {};
	const cases = {
		Users: () =>
			renderInMain(UsersScreen, {
				users: [user],
				roles: [],
				disableError: failure,
				onCreate: none,
				onDisable: none,
				onEnable: none,
				onAssign: none,
				onRevoke: none,
				onResetPassword: none
			}),
		'Access tokens': () =>
			renderInMain(AccessTokensScreen, {
				tokens: [],
				scopes: [],
				confirmRevoke: { id: '1', name: 'laptop' },
				revokeError: failure,
				onCreate: none,
				onRevoke: none,
				onDismissCreated: none
			}),
		Account: () =>
			renderInMain(AccountScreen, {
				user: { username: 'ada', roles: [] },
				error: failure,
				onChangePassword: none
			})
	};
	for (const [name, show] of Object.entries(cases))
		it(name, async () => {
			const screen = await show();
			const alert = screen.getByRole('alert');
			await expect.element(alert).toHaveTextContent(`${SIGNED_OUT} Sign in`);
			await expect
				.element(alert.getByRole('link', { name: 'Sign in' }))
				.toHaveAttribute('target', '_blank');
			await expectNoAxeViolations();
		});
});
