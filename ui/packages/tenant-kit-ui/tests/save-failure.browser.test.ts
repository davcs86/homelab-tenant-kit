import { page, userEvent } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ActionResult } from '$app/forms';
import {
	AccessTokensScreen,
	AccountScreen,
	SENTENCES,
	UsersScreen,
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
const SIGNED_OUT = `Couldn't save. ${SENTENCES.signedOut}`;

/** Answers GET /api/session, in turn, and counts the questions. */
function session(...answers: (Response | Error)[]) {
	const asked: string[] = [];
	vi.stubGlobal('fetch', async (url: string) => {
		asked.push(url);
		const answer = answers.length > 1 ? answers.shift()! : answers[0];
		if (answer instanceof Error) throw answer;
		return answer.clone();
	});
	return asked;
}
const as = (username: string) => Response.json({ username });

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
					title: "Couldn't save.",
					sentence: SENTENCES.signedOut,
					offer: 'sign-in'
				});
	});

	it('without a connection as the button was pressed, nothing was saved', () => {
		expect(saveFailure(error(undefined), false)).toEqual({
			outcome: 'offline',
			title: "Couldn't save.",
			sentence: SENTENCES.notSavedOffline
		});
	});

	it('a lost answer says that nobody can tell (KIT-67)', () => {
		for (const [result, online] of [
			[error(undefined), true],
			[error(504), true],
			[error(504), false],
			[error(undefined, 502), true],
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
				title: "Couldn't save.",
				sentence
			});
		}
	});

	it('an answer that nothing was saved says so', () => {
		for (const result of [error(500), error(503), error(undefined, 503), error(403)])
			for (const online of [true, false])
				expect(saveFailure(result, online)).toEqual({
					outcome: 'server-error',
					title: "Couldn't save.",
					sentence: SENTENCES.notSavedServerError
				});
	});
});

describe('a save after the session ended (KIT-66)', () => {
	async function openSheet() {
		const screen = await renderInMain(SavedAsHarness, {});
		await screen.getByRole('link', { name: 'Add item' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add item' });
		await sheet.getByRole('textbox', { name: 'Name' }).fill('lamp');
		return { sheet, save: () => sheet.getByRole('button', { name: 'Add item' }).click() };
	}

	it('keeps the sheet and every value, says so and offers Sign in in a new tab', async () => {
		kit.result = LOGIN;
		const { sheet, save } = await openSheet();
		await save();
		const alert = sheet.getByRole('alert');
		await expect.element(alert).toHaveTextContent(`${SIGNED_OUT} Sign in`);
		const link = alert.getByRole('link', { name: 'Sign in' });
		await expect.element(link).toHaveAttribute('href', '/login');
		await expect.element(link).toHaveAttribute('target', '_blank');
		await expect.element(sheet.getByRole('textbox', { name: 'Name' })).toHaveValue('lamp');
		expect(document.querySelector('[data-sonner-toast]')).toBeNull();
		expect(kit.gotos).toEqual([]);
		await expectNoAxeViolations('component');
	});

	it('the next Save asks first: nobody is the same alert, the same person goes on', async () => {
		kit.result = LOGIN;
		const asked = session(new Response(null, { status: 401 }), as('sam'));
		const { sheet, save } = await openSheet();
		await save();
		const alert = sheet.getByRole('alert');
		await expect.element(alert).toBeVisible();
		expect(asked).toEqual([]);
		kit.result = SAVED;
		await save();
		await vi.waitFor(() => expect(asked).toEqual(['/api/session']));
		await expect.element(alert).toHaveTextContent(`${SIGNED_OUT} Sign in`);
		expect(kit.submissions).toHaveLength(1);
		await save();
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(page.getByText('Item added')).toBeVisible();
		expect(asked).toHaveLength(2);
		expect(kit.submissions).toEqual([{ name: 'lamp' }, { name: 'lamp' }]);
	});

	it('somebody else: nothing is sent, and the alert offers Reload', async () => {
		kit.result = LOGIN;
		session(as('robin'));
		const { sheet, save } = await openSheet();
		await save();
		const alert = sheet.getByRole('alert');
		await expect.element(alert).toBeVisible();
		kit.result = SAVED;
		await save();
		await expect
			.element(alert)
			.toHaveTextContent("Couldn't save. Someone else is signed in on this device. Reload");
		await expect.element(alert.getByRole('button', { name: 'Reload' })).toBeVisible();
		await expect.element(sheet.getByRole('textbox', { name: 'Name' })).toHaveValue('lamp');
		expect(kit.submissions).toHaveLength(1);
		await expectNoAxeViolations('component');
	});

	it('a question without an answer sends nothing, and says why', async () => {
		kit.result = LOGIN;
		session(
			new TypeError('Failed to fetch'),
			new TypeError('x'),
			new Response('', { status: 503 })
		);
		const online = vi.spyOn(navigator, 'onLine', 'get');
		const { sheet, save } = await openSheet();
		await save();
		const alert = sheet.getByRole('alert');
		await expect.element(alert).toHaveTextContent(`${SIGNED_OUT} Sign in`);
		kit.result = SAVED;
		online.mockReturnValue(false);
		await save();
		await expect.element(alert).toHaveTextContent(`Couldn't save. ${SENTENCES.notSavedOffline}`);
		online.mockReturnValue(true);
		for (let i = 0; i < 2; i++) {
			await save();
			await expect
				.element(alert)
				.toHaveTextContent(`Couldn't save. ${SENTENCES.notSavedServerError}`);
		}
		expect(kit.submissions).toHaveLength(1);
		await expect
			.element(sheet.getByRole('button', { name: 'Add item' }))
			.not.toHaveAttribute('aria-busy');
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
		expect(kit.refreshes).toBe(1);
	});

	it('closing the sheet while the question waits leaves no busy form behind', async () => {
		kit.result = LOGIN;
		let answer!: (r: Response) => void;
		const { sheet, save } = await openSheet();
		await save();
		await expect.element(sheet.getByRole('alert')).toBeVisible();
		vi.stubGlobal('fetch', () => new Promise<Response>((resolve) => (answer = resolve)));
		await save();
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();
		answer(new Response(null, { status: 401 }));
		await expect.element(page.getByRole('alert')).toHaveTextContent(`${SIGNED_OUT} Sign in`);
		expect(kit.submissions).toHaveLength(1);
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
