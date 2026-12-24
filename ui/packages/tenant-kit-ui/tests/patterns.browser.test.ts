import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { cdp, page, userEvent } from 'vitest/browser';
import type { ActionResult, SubmitFunction } from '$app/forms';
import {
	MIN_PASSWORD_LENGTH,
	SENTENCES,
	SetPasswordForm,
	SsoSection,
	drawerRoutes,
	failedSave,
	passwordProblem,
	passwordProblems,
	toast
} from '../src/lib/index.js';
import { kit, page as appPage } from './app/kit.svelte.js';
import { expectNoAxeViolations } from './axe.js';
import DrawerFocusHarness from './fixtures/DrawerFocusHarness.svelte';
import DrawerHarness from './fixtures/DrawerHarness.svelte';
import FormPageHarness from './fixtures/FormPageHarness.svelte';
import SavedAsHarness from './fixtures/SavedAsHarness.svelte';
import { saved } from './fixtures/saved-options.js';
import UndoAlertHarness from './fixtures/UndoAlertHarness.svelte';
import ThemeSheetHarness from './fixtures/ThemeSheetHarness.svelte';
import PageUnderSheetHarness from './fixtures/PageUnderSheetHarness.svelte';
import NewUserPage from './fixtures/routes/(app)/users/new/+page.svelte';
import { closeAnyDrawer, renderInMain } from './render.js';

const OFFLINE = "No connection, so this wasn't saved. Try again when you're back online.";
const SERVER_ERROR =
	"Something went wrong on our side and this wasn't saved. Try again in a moment.";

const SERVER_FAILED = {
	type: 'error',
	status: 500,
	error: { message: 'Internal Error' }
} as ActionResult;

// As enhance reports a request that failed: a 500 without a status of its own.
const NO_REQUEST = {
	type: 'error',
	error: { status: 500, message: 'Internal Error' }
} as ActionResult;

/** What a page's data answer: loadAgain asks for them before it loads the page. */
const LOADED = () => Response.json({ type: 'data', nodes: [] });

const style = (el: Element) => getComputedStyle(el);

beforeEach(() => {
	kit.reset();
	toast.dismiss();
	vi.stubGlobal('fetch', async () => LOADED());
});
afterEach(closeAnyDrawer);

describe('drawerRoutes', () => {
	const loader = () => Promise.resolve({ default: NewUserPage });
	const pages = (...ids: string[]) => Object.fromEntries(ids.map((id) => [id, loader]));

	it('matches [param] segments and skips (group) directories', () => {
		const routes = drawerRoutes(
			pages(
				'/src/routes/(app)/users/new/+page.svelte',
				'/src/routes/(app)/users/[id]/+page.svelte',
				'/src/routes/(app)/(admin)/tokens/[token]/edit/+page.svelte',
				'/src/routes/+page.svelte'
			)
		);
		expect(routes.match('/users/new')).toBe(loader);
		expect(routes.match('/users/u-1')).toBe(loader);
		expect(routes.match('/tokens/t-9/edit')).toBe(loader);
		expect(routes.match('/')).toBe(loader);
		expect(routes.match('/users')).toBeUndefined();
		expect(routes.match('/users/u-1/more')).toBeUndefined();
		expect(routes.match('/(app)/users/new')).toBeUndefined();
		expect(routes.match('/tokens/t-9/edit/')).toBeUndefined();
	});

	it('prefers a fixed segment to a parameter, whatever the glob order', () => {
		const fixed = () => Promise.resolve({ default: NewUserPage });
		const param = () => Promise.resolve({ default: NewUserPage });
		const routes = drawerRoutes({
			'/src/routes/users/[id]/+page.svelte': param,
			'/src/routes/users/new/+page.svelte': fixed
		});
		expect(routes.match('/users/new')).toBe(fixed);
		expect(routes.match('/users/old')).toBe(param);
	});

	it('takes another base', () => {
		const routes = drawerRoutes(pages('./routes/(app)/users/new/+page.svelte'), './routes');
		expect(routes.match('/users/new')).toBe(loader);
	});

	it('matches a [param=matcher] segment only where the matcher passed in takes it, decoded', () => {
		const seen: string[] = [];
		const tracker = (param: string) => {
			seen.push(param);
			return ['feed', 'sleep', 'nappy change'].includes(param);
		};
		const log = () => Promise.resolve({ default: NewUserPage });
		const entry = () => Promise.resolve({ default: NewUserPage });
		const routes = drawerRoutes(
			{
				'/src/routes/(app)/kids/[kid]/log/[tracker=tracker]/+page.svelte': log,
				'/src/routes/(app)/kids/[kid]/log/[tracker=tracker]/[entry]/+page.svelte': entry
			},
			{ matchers: { tracker } }
		);
		expect(routes.match('/kids/k-1/log/feed')).toBe(log);
		expect(routes.match('/kids/k-1/log/nappy%20change')).toBe(log);
		expect(routes.match('/kids/k-1/log/sleep/e-9')).toBe(entry);
		expect(seen).toContain('nappy change');
		expect(routes.match('/kids/k-1/log/walk')).toBeUndefined();
		expect(routes.match('/kids/k-1/log/walk/e-9')).toBeUndefined();
		expect(routes.match('/kids/k-1/log/%E0%A4%A')).toBeUndefined();
		expect(routes.match('/kids/k-1/log/feed/')).toBeUndefined();
		expect(routes.match('/kids/k-1/log')).toBeUndefined();
	});

	it('prefers a fixed segment to a matcher, and a matcher to a plain parameter, as SvelteKit does', () => {
		const fixed = () => Promise.resolve({ default: NewUserPage });
		const matched = () => Promise.resolve({ default: NewUserPage });
		const param = () => Promise.resolve({ default: NewUserPage });
		const routes = drawerRoutes(
			{
				'/src/routes/log/[any]/+page.svelte': param,
				'/src/routes/log/[kind=kind]/+page.svelte': matched,
				'/src/routes/log/settings/+page.svelte': fixed
			},
			{ matchers: { kind: (p) => p !== 'other' } }
		);
		expect(routes.match('/log/settings')).toBe(fixed);
		expect(routes.match('/log/feed')).toBe(matched);
		expect(routes.match('/log/other')).toBe(param);
	});

	it('takes another base with matchers, and a base alone as before', () => {
		const routes = drawerRoutes(pages('./routes/log/[kind=kind]/+page.svelte'), {
			base: './routes',
			matchers: { kind: () => true }
		});
		expect(routes.match('/log/feed')).toBe(loader);
	});

	it('refuses a matcher it was not given, naming the route and the matcher', () => {
		const id = '/src/routes/log/[kind=kind]/+page.svelte';
		expect(() => drawerRoutes(pages(id))).toThrow(`${id}: [kind=kind] needs the kind matcher`);
		expect(() => drawerRoutes(pages(id), { matchers: { other: () => true } })).toThrow(
			`${id}: [kind=kind] needs the kind matcher`
		);
	});

	it('refuses rest parameters and optional parameters, naming the route', () => {
		for (const id of [
			'/src/routes/files/[...path]/+page.svelte',
			'/src/routes/[[lang]]/about/+page.svelte',
			'/src/routes/v[n]/+page.svelte',
			'/src/routes/log/[kind=]/+page.svelte'
		]) {
			expect(() => drawerRoutes(pages(id), { matchers: { kind: () => true } }), id).toThrow(id);
		}
		expect(() => drawerRoutes(pages('/elsewhere/users/+page.svelte'))).toThrow(
			'/elsewhere/users/+page.svelte'
		);
	});
});

describe('DrawerHost and FormSheet', () => {
	it('a data-drawer link opens its page in a sheet, in embed mode', async () => {
		kit.preload = () => ({ type: 'loaded', status: 200, data: { team: 'Ops' } });
		const screen = await renderInMain(DrawerHarness, {});
		await screen.getByRole('link', { name: 'Add user' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await expect.element(sheet).toBeVisible();
		expect(kit.preloads).toEqual(['/users/new']);
		expect(appPage.state.drawer).toMatchObject({ href: '/users/new', title: 'Add user' });
		await expect.element(sheet.getByText('Team Ops')).toBeVisible();
		// Embed mode: the page's own header and back link are the sheet's, and Cancel closes it.
		await expect
			.element(sheet.getByRole('link', { name: 'Back to users' }))
			.not.toBeInTheDocument();
		await expect.element(sheet.getByRole('heading', { level: 1 })).not.toBeInTheDocument();
		await expect.element(sheet.getByRole('button', { name: 'Cancel' })).toBeVisible();
		expect(style(sheet.element()).maxWidth).toBe('480px');
		await expectNoAxeViolations('component');
		await sheet.getByRole('button', { name: 'Cancel' }).click();
		await expect.element(sheet).not.toBeInTheDocument();
		expect(appPage.state.drawer).toBeUndefined();
	});

	it('Escape and Close close the sheet and return focus to the link', async () => {
		const screen = await renderInMain(DrawerHarness, {});
		const link = screen.getByRole('link', { name: 'Add user' });
		const sheet = page.getByRole('dialog', { name: 'Add user' });

		await link.click();
		await expect.element(sheet).toBeVisible();
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(link).toHaveFocus();
		await vi.waitFor(() => expect(appPage.state.drawer).toBeUndefined());

		await link.click();
		await sheet.getByRole('button', { name: 'Close' }).click();
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(link).toHaveFocus();
		await vi.waitFor(() => expect(appPage.state.drawer).toBeUndefined());
	});

	it('a modified click, or a link whose page is not loaded, does not open a sheet', async () => {
		const screen = await renderInMain(DrawerHarness, {});
		const link = screen.getByRole('link', { name: 'Add user' }).element();
		// Stops the browser's own navigation after the host has seen the click.
		link.addEventListener('click', (e) => e.preventDefault());
		for (const modifier of ['ctrlKey', 'metaKey', 'shiftKey', 'altKey'] as const) {
			link.dispatchEvent(
				new MouseEvent('click', { bubbles: true, cancelable: true, [modifier]: true })
			);
		}
		link.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 1 }));
		expect(kit.preloads).toEqual([]);
		await expect.element(page.getByRole('dialog')).not.toBeInTheDocument();

		// A page whose load redirects (no access, say) is visited instead.
		kit.preload = () => ({ type: 'redirect', location: '/login' });
		link.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
		await vi.waitFor(() => expect(kit.gotos).toEqual(['/users/new']));
		expect(appPage.state.drawer).toBeUndefined();
	});

	it('a sheet that cannot open keeps the page and says so, with Try again (KIT-34)', async () => {
		const online = vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(true);
		onTestFinished(() => online.mockRestore());
		const screen = await renderInMain(DrawerHarness, {});
		const link = screen.getByRole('link', { name: 'Add user' });
		const said = (sentence: string) => page.getByRole('alert').filter({ hasText: sentence });
		kit.preload = () => ({ type: 'error', status: 500, error: { message: 'Internal Error' } });
		await link.click();
		await expect.element(said(SENTENCES.serverError)).toBeVisible();
		online.mockReturnValue(false);
		await link.click();
		await expect.element(said(SENTENCES.offline)).toBeVisible();
		await expect.element(said(SENTENCES.serverError)).not.toBeInTheDocument();
		expect(kit.gotos).toEqual([]);
		expect(appPage.state.drawer).toBeUndefined();

		// Try again opens the sheet, and Escape gives the focus back to the link.
		kit.preload = () => ({ type: 'loaded', status: 200, data: { team: 'Ops' } });
		await page.getByRole('button', { name: 'Try again' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await expect.element(sheet.getByText('Team Ops')).toBeVisible();
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(link).toHaveFocus();
	});

	it('a page that is gone or forbidden is visited, and so is one of a newer version of the app (KIT-34)', async () => {
		const screen = await renderInMain(DrawerHarness, {});
		const link = screen.getByRole('link', { name: 'Add user' });
		for (const status of [403, 404]) {
			kit.preload = () => ({ type: 'error', status, error: { message: 'No' } });
			await link.click();
		}
		await vi.waitFor(() => expect(kit.gotos).toEqual(['/users/new', '/users/new']));
		// Its files are gone after a deploy, so trying again could never open it.
		kit.updated = true;
		kit.preload = () => ({ type: 'error', status: 500, error: { message: 'Internal Error' } });
		await link.click();
		await vi.waitFor(() => expect(kit.gotos).toHaveLength(3));
		await expect.element(page.getByRole('alert')).not.toBeInTheDocument();
	});

	it('savedAs on a page toasts the message after the redirect, and not after a refusal (KIT-34)', async () => {
		const screen = await renderInMain(FormPageHarness, {});
		kit.result = { type: 'failure', status: 400, data: { message: 'Taken' }, location: '/' };
		await screen.getByRole('button', { name: 'Add user' }).click();
		await vi.waitFor(() => expect(appPage.form).toEqual({ message: 'Taken' }));
		await expect.element(page.getByText('User added')).not.toBeInTheDocument();
		kit.result = { type: 'redirect', status: 303, location: '/users' };
		await screen.getByRole('button', { name: 'Add user' }).click();
		await expect.element(page.getByText('User added')).toBeVisible();
		expect(kit.gotos).toEqual(['/users']);
	});

	it('savedAs closes the sheet, refreshes the page and toasts the message', async () => {
		kit.result = { type: 'redirect', status: 303, location: '/users' };
		const screen = await renderInMain(DrawerHarness, {});
		await screen.getByRole('link', { name: 'Add user' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await sheet.getByRole('textbox', { name: 'Username' }).fill('ada');
		await sheet.getByRole('button', { name: 'Add user' }).click();
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(page.getByText('User added')).toBeVisible();
		expect(kit.submissions).toEqual([{ username: 'ada', note: '' }]);
		expect(appPage.state.drawer).toBeUndefined();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
	});

	// Kit v1.4.2: a 404 is the record gone (deleted elsewhere under an open form); retrying cannot help, so the page
	// applies it and SvelteKit renders the error page, in a sheet or not. A 5xx and a network failure stay failedSave.
	it('a save answered 404 renders the error page from a sheet, with no "try again"', async () => {
		kit.result = { type: 'error', status: 404, error: { message: 'Not Found' } } as ActionResult;
		const screen = await renderInMain(DrawerHarness, {});
		await screen.getByRole('link', { name: 'Add user' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await sheet.getByRole('textbox', { name: 'Username' }).fill('ada');
		await sheet.getByRole('button', { name: 'Add user' }).click();
		await vi.waitFor(() => expect(kit.errors).toEqual([404]));
		await expect
			.element(page.getByText("Couldn't save.", { exact: false }))
			.not.toBeInTheDocument();
	});

	it('without a sheet, a 404 renders the error page and a 500 is an alert above the form that stays (KIT-38)', async () => {
		const screen = await renderInMain(FormPageHarness, {});
		const name = screen.getByRole('textbox', { name: 'Username' });
		const save = screen.getByRole('button', { name: 'Add user' });
		await name.fill('ada');
		kit.result = { type: 'error', status: 404, error: { message: 'Not Found' } } as ActionResult;
		await save.click();
		await vi.waitFor(() => expect(kit.errors).toEqual([404]));
		await expect
			.element(page.getByText("Couldn't save.", { exact: false }))
			.not.toBeInTheDocument();
		kit.result = SERVER_FAILED;
		await save.click();
		const alert = screen.getByRole('alert');
		await expect.element(alert).toHaveTextContent(`Couldn't save. ${SERVER_ERROR}`);
		expect(document.querySelector('[data-sonner-toast]')).toBeNull();
		const form = save.element().closest('form')!;
		expect(
			alert.element().compareDocumentPosition(form) & Node.DOCUMENT_POSITION_FOLLOWING
		).toBeTruthy();
		await expect.element(name).toHaveValue('ada');
		expect(kit.errors).toEqual([404]);
		await expectNoAxeViolations();

		// It goes at the next submit, before the answer.
		let answer!: () => void;
		kit.held = new Promise((resolve) => (answer = resolve));
		await save.click();
		await expect.element(alert).not.toBeInTheDocument();
		answer();
		await expect.element(alert).toBeVisible();
	});

	it('a page tells its own failures again once a sheet over it has closed (KIT-38)', async () => {
		const screen = await renderInMain(PageUnderSheetHarness, {});
		kit.result = SERVER_FAILED;
		await screen.getByRole('link', { name: 'Add item' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add item' });
		await sheet.getByRole('button', { name: 'Add item' }).click();
		await expect.element(sheet.getByRole('alert')).toBeVisible();
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(screen.getByRole('alert')).not.toBeInTheDocument();
		await screen.getByRole('button', { name: 'Add user' }).click();
		await expect
			.element(screen.getByRole('alert'))
			.toHaveTextContent(`Couldn't save. ${SERVER_ERROR}`);
	});

	it('a failure of a sheet that was closed meanwhile is not told on the form under it (KIT-38)', async () => {
		const screen = await renderInMain(PageUnderSheetHarness, {});
		kit.result = SERVER_FAILED;
		let answer!: () => void;
		kit.held = new Promise((resolve) => (answer = resolve));
		await screen.getByRole('link', { name: 'Add item' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add item' });
		await sheet.getByRole('button', { name: 'Add item' }).click();
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();
		answer();
		const failed = page.getByRole('listitem').filter({ hasText: "Couldn't save." });
		await expect.element(failed).toBeVisible();
		expect(document.querySelectorAll('[role="alert"]')).toHaveLength(1);
		expect(document.querySelector('[data-sonner-toast] [role="alert"]')).not.toBeNull();
		// The alert is the one region that reads the words, not the toast around it as well.
		await expect.element(failed).toHaveAttribute('aria-live', 'off');
	});

	describe('savedAs options (kit v1.4.2)', () => {
		afterEach(() => {
			saved.options = 'Item added';
			vi.unstubAllGlobals();
		});

		/** Answers a page's data, and the actions as `action` does. */
		function answers(action: (url: string, init: RequestInit) => Response | Promise<Response>) {
			vi.stubGlobal('fetch', async (url: string, init: RequestInit) =>
				init === undefined ? LOADED() : action(url, init)
			);
		}

		async function save(options: typeof saved.options) {
			saved.options = options;
			const screen = await renderInMain(SavedAsHarness, {});
			await screen.getByRole('link', { name: 'Add item' }).click();
			const sheet = page.getByRole('dialog', { name: 'Add item' });
			await sheet.getByRole('textbox', { name: 'Name' }).fill('lamp');
			await sheet.getByRole('button', { name: 'Add item' }).click();
			return sheet;
		}

		it("after: 'close' is the string's behaviour: close, refresh, toast", async () => {
			kit.result = { type: 'redirect', status: 303, location: '/items' };
			const sheet = await save({ message: 'Item added', after: 'close' });
			await expect.element(sheet).not.toBeInTheDocument();
			await expect.element(page.getByText('Item added')).toBeVisible();
			await vi.waitFor(() => expect(kit.refreshes).toBe(1));
			expect(kit.gotos).toEqual([]);
		});

		it("after: 'follow' closes the sheet and goes where the action redirected", async () => {
			kit.result = { type: 'redirect', status: 303, location: '/items/i-7' };
			const sheet = await save({ message: 'Item added', after: 'follow' });
			await expect.element(sheet).not.toBeInTheDocument();
			await expect.element(page.getByText('Item added')).toBeVisible();
			expect(kit.gotos).toEqual(['/items/i-7']);
			expect(kit.refreshes).toBe(0);
		});

		it("after: 'stay' keeps the sheet open with the form reset, for the next one", async () => {
			kit.result = { type: 'success', status: 200, data: {}, location: '/' };
			answers(() => new Response());
			const sheet = await save({ message: 'Item added', after: 'stay' });
			await expect.element(page.getByText('Item added')).toBeVisible();
			await expect.element(sheet).toBeVisible();
			await expect.element(sheet.getByRole('textbox', { name: 'Name' })).toHaveValue('');
			expect(appPage.state.drawer).toBeDefined();
			// The page under it loads when the sheet closes, so what is being typed stays (KIT-67).
			expect(kit.refreshes).toBe(0);
			await userEvent.keyboard('{Escape}');
			await expect.element(sheet).not.toBeInTheDocument();
			await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		});

		it('inPlace saves without refreshing the page under the sheet', async () => {
			kit.result = { type: 'redirect', status: 303, location: '/items' };
			const sheet = await save({ message: 'Item added', inPlace: true });
			await expect.element(sheet).not.toBeInTheDocument();
			await expect.element(page.getByText('Item added')).toBeVisible();
			expect(kit.refreshes).toBe(0);
		});

		it('undo offers Undo in the toast, which posts the undo action and refreshes', async () => {
			kit.result = { type: 'redirect', status: 303, location: '/items' };
			const posts: {
				url: string;
				body: Record<string, FormDataEntryValue>;
				action: string | null;
			}[] = [];
			answers((url, init) => {
				posts.push({
					url,
					body: Object.fromEntries(init.body as FormData),
					action: new Headers(init.headers).get('x-sveltekit-action')
				});
				return new Response(JSON.stringify({ type: 'success', status: 200 }));
			});
			await save({ message: 'Item added', undo: { action: '?/remove', data: { id: 'i-7' } } });
			await expect.element(page.getByText('Item added')).toBeVisible();
			await page.getByRole('button', { name: 'Undo' }).click();
			await expect.element(page.getByText('Undone')).toBeVisible();
			expect(posts).toEqual([{ url: '?/remove', body: { id: 'i-7' }, action: 'true' }]);
			await vi.waitFor(() => expect(kit.refreshes).toBe(2));
		});

		it('a failed undo says so, and Try again posts it again (KIT-38)', async () => {
			kit.result = { type: 'redirect', status: 303, location: '/items' };
			let status = 500;
			answers(() =>
				Response.json(
					status === 200 ? { type: 'success', status } : { type: 'error', error: { status } },
					{ status }
				)
			);
			await save({ message: 'Item added', undo: { action: '?/remove', data: { id: 'i-7' } } });
			await page.getByRole('button', { name: 'Undo' }).click();
			const failed = page.getByRole('alert').filter({ hasText: SERVER_ERROR });
			await expect.element(failed).toBeVisible();
			await expect.element(failed).toHaveTextContent(`Couldn't save. ${SERVER_ERROR} Try again`);
			expect(kit.refreshes).toBe(1);
			status = 200;
			await failed.getByRole('button', { name: 'Try again' }).click();
			await expect.element(page.getByText('Undone')).toBeVisible();
			await expect.element(failed).not.toBeInTheDocument();
			await vi.waitFor(() => expect(kit.refreshes).toBe(2));
		});

		it('two taps on Undo, or on Try again, post once', async () => {
			kit.result = { type: 'redirect', status: 303, location: '/items' };
			let posts = 0;
			let status = 500;
			answers(() => {
				posts += 1;
				return Response.json(
					status === 200 ? { type: 'success', status } : { type: 'error', error: { status } },
					{ status }
				);
			});
			await save({ message: 'Item added', undo: { action: '?/remove', data: { id: 'i-7' } } });
			await page.getByRole('button', { name: 'Undo' }).dblClick();
			const again = page.getByRole('alert').getByRole('button', { name: 'Try again' });
			await expect.element(again).toBeVisible();
			expect(posts).toBe(1);
			status = 200;
			await again.dblClick();
			await expect.element(page.getByText('Undone')).toBeVisible();
			expect(posts).toBe(2);
		});

		it('a refused undo has no form to open again', async () => {
			kit.result = { type: 'redirect', status: 303, location: '/items' };
			answers(() => Response.json({ type: 'failure', status: 409 }, { status: 409 }));
			await save({ message: 'Item added', undo: { action: '?/remove', data: { id: 'i-7' } } });
			await page.getByRole('button', { name: 'Undo' }).click();
			await expect.element(page.getByText(`Couldn't save. ${SERVER_ERROR}`)).toBeVisible();
		});

		for (const [what, lost] of [
			['no answer', () => Promise.reject(new TypeError('Failed to fetch'))],
			['a proxy answered', async () => new Response('<h1>Bad Gateway</h1>', { status: 502 })],
			['the time limit', async () => Response.json({ type: 'failure' }, { status: 504 })]
		] as [string, () => Promise<Response>][])
			it(`an undo without an answer (${what}) cannot be tried again, and the list loads (KIT-67)`, async () => {
				kit.result = { type: 'redirect', status: 303, location: '/items' };
				answers(lost);
				await save({ message: 'Item added', undo: { action: '?/remove', data: { id: 'i-7' } } });
				await page.getByRole('button', { name: 'Undo' }).click();
				const failed = page.getByRole('alert');
				await expect.element(failed).toHaveTextContent(SENTENCES.noAnswer);
				expect(failed.element().querySelector('button, a')).toBeNull();
				await vi.waitFor(() => expect(kit.refreshes).toBe(2));
			});

		// Kit v1.4.2: the open sheet's modal turns pointer events off on the page; the toasts keep theirs.
		it("a toast's Undo is clickable while a sheet is open, and the page behind it is not", async () => {
			kit.result = { type: 'success', status: 200, data: {}, location: '/' };
			const posts: string[] = [];
			answers((url) => {
				posts.push(url);
				return new Response(JSON.stringify({ type: 'success', status: 200 }));
			});
			const sheet = await save({
				message: 'Item added',
				after: 'stay',
				undo: { action: '?/remove', data: { id: 'i-7' } }
			});
			await expect.element(sheet).toBeVisible();
			const undo = page.getByRole('button', { name: 'Undo' });
			await expect.element(undo).toBeVisible();
			const behind = page.getByRole('link', { name: 'Add item' }).element();
			const box = behind.getBoundingClientRect();
			expect(document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2)).not.toBe(
				behind
			);
			const button = undo.element().getBoundingClientRect();
			expect(
				document.elementFromPoint(button.x + button.width / 2, button.y + button.height / 2)
			).toBe(undo.element());
			await undo.click();
			await vi.waitFor(() => expect(posts).toEqual(['?/remove']));
			await expect.element(sheet).toBeVisible();
		});

		it('without JavaScript, UndoAlert on the redirected page is the Undo: a form that posts the undo action', async () => {
			const screen = await renderInMain(UndoAlertHarness, {});
			await expect.element(screen.getByText('Item added.')).toBeVisible();
			const form = screen.getByRole('button', { name: 'Undo' }).element().closest('form')!;
			expect(form.method).toBe('post');
			expect(form.getAttribute('action')).toBe('?/undo');
			expect(Object.fromEntries(new FormData(form))).toEqual({ id: 'i-7' });
			await expectNoAxeViolations('component');
			await screen.rerender({ data: { id: 'i-7', content: ['a', 'b'] } });
			expect(new FormData(form).getAll('content')).toEqual(['a', 'b']);
		});
	});

	// Kit v1.4.2: a data-drawer-focus link (a FormSheet's initialFocus) opens the sheet on that field.
	it('data-drawer-focus opens the sheet on the named field; without it the focus is as before', async () => {
		const screen = await renderInMain(DrawerFocusHarness, {});
		await screen.getByRole('link', { name: 'Edit note' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await expect.element(sheet.getByRole('textbox', { name: 'Note' })).toHaveFocus();
		expect(appPage.state.drawer).toMatchObject({ href: '/users/new', focus: 'note' });
		history.back();
		await expect.element(sheet).not.toBeInTheDocument();
		await screen.getByRole('link', { name: 'Add user' }).click();
		await expect.element(sheet).toBeVisible();
		await expect.element(sheet.getByRole('textbox', { name: 'Note' })).not.toHaveFocus();
		await expect.element(sheet.getByRole('textbox', { name: 'Username' })).toHaveFocus();
	});

	it('a refused save stays in the sheet with the page answer', async () => {
		kit.result = { type: 'failure', status: 400, data: { message: 'Taken' }, location: '/' };
		const screen = await renderInMain(DrawerHarness, {});
		await screen.getByRole('link', { name: 'Add user' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await sheet.getByRole('textbox', { name: 'Username' }).fill('ada');
		await sheet.getByRole('button', { name: 'Add user' }).click();
		await vi.waitFor(() => expect(appPage.form).toEqual({ message: 'Taken' }));
		await expect.element(sheet).toBeVisible();
		await expect.element(sheet.getByRole('textbox', { name: 'Username' })).toHaveValue('ada');
		expect(kit.refreshes).toBe(0);
	});

	it('a refusal stays in a sheet that was opened with a query (KIT-65)', async () => {
		kit.result = {
			type: 'failure',
			status: 400,
			data: { message: 'Taken' },
			location: '/users/new'
		};
		const screen = await renderInMain(DrawerHarness, { href: '/users/new?team=2' });
		await screen.getByRole('link', { name: 'Add user' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await sheet.getByRole('textbox', { name: 'Username' }).fill('ada');
		await sheet.getByRole('button', { name: 'Add user' }).click();
		await expect.element(sheet.getByText('Answer: Taken')).toBeVisible();
		await expect.element(sheet.getByRole('textbox', { name: 'Username' })).toHaveValue('ada');
		expect(kit.gotos).toEqual([]);
	});

	for (const [cause, online, result, reason] of [
		['offline', false, NO_REQUEST, `Couldn't save. ${OFFLINE}`],
		[
			'a server error',
			true,
			{ type: 'error', status: 500, error: { message: 'Internal Error' }, location: '/' },
			`Couldn't save. ${SERVER_ERROR}`
		],
		['an unreachable server', true, NO_REQUEST, SENTENCES.noAnswer]
	] as [string, boolean, ActionResult, string][]) {
		it(`a save that fails (${cause}) keeps the sheet open with every value and says why`, async () => {
			vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(online);
			kit.result = result;
			const screen = await renderInMain(DrawerHarness, {});
			await screen.getByRole('link', { name: 'Add user' }).click();
			const sheet = page.getByRole('dialog', { name: 'Add user' });
			await sheet.getByRole('textbox', { name: 'Username' }).fill('ada');
			await sheet.getByRole('textbox', { name: 'Note' }).fill('on call');
			await sheet.getByRole('button', { name: 'Add user' }).click();
			const alert = sheet.getByRole('alert');
			await expect.element(alert).toHaveTextContent(reason);
			await expect.element(sheet).toBeVisible();
			await expect.element(sheet.getByRole('textbox', { name: 'Username' })).toHaveValue('ada');
			await expect.element(sheet.getByRole('textbox', { name: 'Note' })).toHaveValue('on call');
			expect(kit.refreshes).toBe(0);
			await expectNoAxeViolations('component');

			// The same button retries; a success clears the alert with the sheet.
			kit.result = { type: 'success', status: 200, location: '/' };
			await sheet.getByRole('button', { name: 'Add user' }).click();
			await expect.element(sheet).not.toBeInTheDocument();
			await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		});
	}

	it('a new refusal clears the older "Couldn\'t save" alert (KIT-50)', async () => {
		kit.result = SERVER_FAILED;
		const screen = await renderInMain(DrawerHarness, {});
		await screen.getByRole('link', { name: 'Add user' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await sheet.getByRole('button', { name: 'Add user' }).click();
		await expect
			.element(sheet.getByRole('alert'))
			.toHaveTextContent(`Couldn't save. ${SERVER_ERROR}`);
		kit.result = { type: 'failure', status: 400, data: { message: 'Taken' }, location: '/' };
		await sheet.getByRole('button', { name: 'Add user' }).click();
		await expect.element(sheet.getByText('Answer: Taken')).toBeVisible();
		await expect.element(sheet.getByRole('alert')).not.toBeInTheDocument();
	});

	it('a sheet opens without the answer to a submission made before it', async () => {
		kit.result = { type: 'failure', status: 400, data: { message: 'Taken' }, location: '/' };
		const screen = await renderInMain(DrawerHarness, {});
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await screen.getByRole('link', { name: 'Add user' }).click();
		await sheet.getByRole('button', { name: 'Add user' }).click();
		await expect.element(sheet.getByText('Answer: Taken')).toBeVisible();
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();
		expect(appPage.form).toEqual({ message: 'Taken' });

		// page.form outlives the sheet; the page opened again does not show it, and does show the next answer.
		await screen.getByRole('link', { name: 'Add user' }).click();
		await expect.element(sheet).toBeVisible();
		await expect.element(sheet.getByText('Answer: Taken')).not.toBeInTheDocument();
		kit.result = { type: 'failure', status: 400, data: { message: 'Taken again' }, location: '/' };
		await sheet.getByRole('button', { name: 'Add user' }).click();
		await expect.element(sheet.getByText('Answer: Taken again')).toBeVisible();
	});

	it('failedSave keeps the open sheet and its values, and toasts when no sheet is open', async () => {
		const screen = await renderInMain(DrawerHarness, {});
		await screen.getByRole('link', { name: 'Add user' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await sheet.getByRole('textbox', { name: 'Username' }).fill('ada');
		failedSave('The list moved on.');
		await expect
			.element(sheet.getByRole('alert'))
			.toHaveTextContent("Couldn't save. The list moved on.");
		await expect.element(sheet.getByRole('textbox', { name: 'Username' })).toHaveValue('ada');
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();

		// A sheet opened again starts without the old failure.
		await screen.getByRole('link', { name: 'Add user' }).click();
		await expect.element(sheet).toBeVisible();
		await expect.element(sheet.getByRole('alert')).not.toBeInTheDocument();
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();

		failedSave('The list moved on.');
		await expect.element(page.getByText("Couldn't save. The list moved on.")).toBeVisible();
	});

	it('without a sheet the page is the no-JS route: its header, and Cancel a link', async () => {
		const screen = await renderInMain(NewUserPage, { data: { team: 'Ops' } });
		await expect.element(screen.getByRole('heading', { level: 1, name: 'Add user' })).toBeVisible();
		await expect.element(screen.getByRole('link', { name: 'Back to users' })).toBeVisible();
		const cancel = screen.getByRole('link', { name: 'Cancel' });
		await expect.element(cancel).toHaveAttribute('href', '/users');
		expect(document.title).toBe('Add user');
		const form = screen.getByRole('button', { name: 'Add user' }).element().closest('form')!;
		expect(form.method).toBe('post');
		expect(form.noValidate).toBe(true);
	});
});

describe('ThemeSheet', () => {
	const root = document.documentElement;

	beforeEach(() => {
		document.cookie = 'tenantkit_theme=light; Path=/';
		root.dataset.theme = 'light';
		// The theme script has run, as it has on every kit page with JavaScript.
		root.dataset.resolved = 'light';
	});
	afterEach(async () => {
		document.cookie = 'tenantkit_theme=; Path=/; Max-Age=0';
		delete root.dataset.theme;
		delete root.dataset.resolved;
		await cdp().send('Emulation.setEmulatedMedia', { features: [] });
	});

	it('Light, Dark and Auto rows apply at once; Done is 56 px and closes it', async () => {
		await cdp().send('Emulation.setEmulatedMedia', {
			features: [{ name: 'prefers-color-scheme', value: 'dark' }]
		});
		const screen = await renderInMain(ThemeSheetHarness, {});
		const trigger = screen.getByRole('button', { name: 'Change theme' });
		await trigger.click();
		const sheet = page.getByRole('dialog', { name: 'Change theme' });
		await expect.element(sheet).toBeVisible();
		await expect.element(sheet.getByRole('group', { name: 'Theme' })).toBeVisible();
		// The sheet's title says it; the legend only names the group.
		expect(sheet.getByText('Theme', { exact: true }).element().getBoundingClientRect().width).toBe(
			1
		);
		await expect.element(sheet.getByRole('radio', { name: 'Light' })).toBeChecked();
		for (const [name, description] of [
			['Light', 'Bright background.'],
			['Dark', 'Dimmed background, easier at night.'],
			['Auto', 'Follows your device setting.']
		]) {
			await expect
				.element(sheet.getByRole('radio', { name }))
				.toHaveAccessibleDescription(description);
		}
		await expectNoAxeViolations('component');

		await sheet.getByText('Dark', { exact: true }).click();
		expect(root.dataset.theme).toBe('dark');
		expect(root.dataset.resolved).toBe('dark');
		expect(document.cookie).toContain('tenantkit_theme=dark');

		await sheet.getByText('Light', { exact: true }).click();
		expect(root.dataset.theme).toBe('light');
		expect(root.dataset.resolved).toBe('light');

		await sheet.getByText('Auto', { exact: true }).click();
		expect(root.dataset.theme).toBe('auto');
		expect(root.dataset.resolved).toBe('dark');
		expect(document.cookie).toContain('tenantkit_theme=auto');

		const done = sheet.getByRole('button', { name: 'Done' });
		expect(style(done.element()).height).toBe('56px');
		await done.click();
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(trigger).toHaveFocus();
	});

	it('opens on the stored choice', async () => {
		document.cookie = 'tenantkit_theme=auto; Path=/';
		const screen = await renderInMain(ThemeSheetHarness, {});
		await screen.getByRole('button', { name: 'Change theme' }).click();
		await expect
			.element(page.getByRole('dialog').getByRole('radio', { name: 'Auto' }))
			.toBeChecked();
	});
});

describe('passwordProblems', () => {
	it('refuses what the API would refuse as too long: 1024 bytes are the most', () => {
		for (const most of ['a'.repeat(1024), 'é'.repeat(512)]) {
			expect(passwordProblems(most, most)).toEqual([]);
			expect(passwordProblems(`${most}a`, `${most}a`)).toEqual([
				{ field: 'password', message: 'Use a shorter password' }
			]);
		}
	});

	it('names every problem, the first being that of passwordProblem', () => {
		const long = 'p'.repeat(16);
		expect(passwordProblems(long, long)).toEqual([]);
		expect(passwordProblems('', '')).toEqual([
			{ field: 'password', message: 'Use at least 16 characters' }
		]);
		expect(passwordProblems('abc', 'abd', 4)).toEqual([
			{ field: 'password', message: 'Use at least 4 characters' },
			{ field: 'confirm', message: 'The passwords do not match' }
		]);
		expect(passwordProblem('abc', 'abd', 4)).toEqual(passwordProblems('abc', 'abd', 4)[0]);
		expect(passwordProblem(long, long)).toBeNull();
	});
});

describe('SetPasswordForm', () => {
	const chars = (n: number) => 'p'.repeat(n);

	it('its floor is the API floor, 16 characters', () => {
		expect(MIN_PASSWORD_LENGTH).toBe(16);
	});

	it('refuses blank, too short and a mismatch with the fixed sentences, and accepts 16', async () => {
		const submit = vi.fn<SubmitFunction>();
		const screen = await renderInMain(SetPasswordForm, {
			action: '/account?/password',
			enhance: submit
		});
		const form = screen.container.querySelector('form')!;
		expect(form.noValidate).toBe(true);
		expect(form.method).toBe('post');
		expect(form.getAttribute('action')).toBe('/account?/password');
		const next = screen.getByLabelText('New password');
		const confirm = screen.getByLabelText('Repeat the password');
		await expect.element(next).toHaveAccessibleDescription('At least 16 characters');
		const save = screen.getByRole('button', { name: 'Set password' });

		await save.click();
		await expect.element(next).toHaveAttribute('aria-invalid', 'true');
		// The message says the rule of the hint, which steps aside for it (KIT-43).
		await expect.element(next).toHaveAccessibleDescription('Use at least 16 characters');
		await expect.element(next).toHaveFocus();
		await expect
			.element(screen.getByRole('alert', { name: 'Check the fields with a message.' }))
			.toBeVisible();

		await next.fill(chars(15));
		await confirm.fill(chars(15));
		await save.click();
		await expect.element(next).toHaveAttribute('aria-invalid', 'true');
		await expect.element(next).toHaveAccessibleDescription(/Use at least 16 characters/);

		await next.fill(chars(16));
		await confirm.fill(chars(17));
		await save.click();
		await expect.element(next).not.toHaveAttribute('aria-invalid');
		await expect.element(confirm).toHaveAttribute('aria-invalid', 'true');
		await expect.element(confirm).toHaveAccessibleDescription('The passwords do not match');
		await expect.element(confirm).toHaveFocus();
		await expect.element(next).toHaveAccessibleDescription('At least 16 characters');
		expect(submit).not.toHaveBeenCalled();
		await expectNoAxeViolations('component');

		await confirm.fill(chars(16));
		await save.click();
		await vi.waitFor(() => expect(submit).toHaveBeenCalledOnce());
		expect(Object.fromEntries(submit.mock.calls[0][0].formData)).toEqual({
			password: chars(16),
			confirm: chars(16)
		});
		await expect.element(confirm).not.toHaveAttribute('aria-invalid');
	});

	it('shows every message at once, and focuses the first refused field (KIT-22)', async () => {
		const screen = await renderInMain(SetPasswordForm, { action: '?/password' });
		await screen.getByLabelText('New password').fill(chars(4));
		await screen.getByLabelText('Repeat the password').fill(chars(5));
		await screen.getByRole('button', { name: 'Set password' }).click();
		const links = screen.getByRole('alert').getByRole('link');
		await expect.element(links.nth(0)).toHaveTextContent('Use at least 16 characters');
		await expect.element(links.nth(1)).toHaveTextContent('The passwords do not match');
		await expect.element(screen.getByLabelText('New password')).toHaveFocus();
		await links.nth(1).click();
		await expect.element(screen.getByLabelText('Repeat the password')).toHaveFocus();
	});

	it('takes its footer: the submit label and Cancel, two buttons of 56 px side by side (KIT-21)', async () => {
		const screen = await renderInMain(SetPasswordForm, {
			action: '?/password',
			labels: { submit: 'Reset password' },
			cancel: '/admin/users'
		});
		const reset = screen.getByRole('button', { name: 'Reset password' }).element();
		const cancel = screen.getByRole('link', { name: 'Cancel' }).element();
		expect(cancel.getAttribute('href')).toBe('/admin/users');
		expect(style(reset).height).toBe('56px');
		const [a, b] = [reset.getBoundingClientRect(), cancel.getBoundingClientRect()];
		expect(b.top).toBe(a.top);
		expect(b.width).toBe(a.width);
		expect(b.height).toBe(56);
	});

	it('counts characters, not UTF-16 units, as the API does', async () => {
		const submit = vi.fn<SubmitFunction>();
		const screen = await renderInMain(SetPasswordForm, { action: '?/password', enhance: submit });
		// Eight emoji are sixteen UTF-16 units but eight characters.
		const short = '\u{1F510}'.repeat(8);
		await screen.getByLabelText('New password').fill(short);
		await screen.getByLabelText('Repeat the password').fill(short);
		await screen.getByRole('button', { name: 'Set password' }).click();
		await expect
			.element(screen.getByLabelText('New password'))
			.toHaveAccessibleDescription(/Use at least 16 characters/);
		expect(submit).not.toHaveBeenCalled();
	});

	it('without enhance it posts natively once the passwords pass', async () => {
		const screen = await renderInMain(SetPasswordForm, {
			action: '?/password',
			minLength: 20,
			labels: { new: 'Password', confirm: 'Repeat the password' }
		});
		const posted: boolean[] = [];
		const record = (e: SubmitEvent) => {
			posted.push(!e.defaultPrevented);
			e.preventDefault();
		};
		document.addEventListener('submit', record);
		try {
			await screen.getByLabelText('Password', { exact: true }).fill(chars(19));
			await screen.getByLabelText('Repeat the password').fill(chars(19));
			await screen.getByRole('button', { name: 'Set password' }).click();
			await expect
				.element(screen.getByLabelText('Password', { exact: true }))
				.toHaveAccessibleDescription(/Use at least 20 characters/);
			await screen.getByLabelText('Password', { exact: true }).fill(chars(20));
			await screen.getByLabelText('Repeat the password').fill(chars(20));
			await screen.getByRole('button', { name: 'Set password' }).click();
			expect(posted).toEqual([false, true]);
		} finally {
			document.removeEventListener('submit', record);
		}
	});

	it("shows the server's refusal of each field, until the next submit has its own", async () => {
		const screen = await renderInMain(SetPasswordForm, {
			action: '?/password',
			errors: passwordProblems('short', 'other'),
			enhance: vi.fn<SubmitFunction>()
		});
		const [next, confirm] = [
			screen.getByLabelText('New password'),
			screen.getByLabelText('Repeat the password')
		];
		await expect.element(next).toHaveAccessibleDescription('Use at least 16 characters');
		await expect.element(confirm).toHaveAccessibleDescription('The passwords do not match');
		expect(screen.getByRole('alert').getByRole('link').elements()).toHaveLength(2);
		await next.fill(chars(16));
		await confirm.fill('other');
		await screen.getByRole('button', { name: 'Set password' }).click();
		await expect.element(next).toHaveAccessibleDescription('At least 16 characters');
		await expect.element(confirm).toHaveAccessibleDescription('The passwords do not match');
	});

	it('shows a server error and a busy state', async () => {
		const screen = await renderInMain(SetPasswordForm, {
			action: '?/password',
			busy: true,
			error: 'This link is no longer valid.'
		});
		await expect
			.element(screen.getByRole('alert'))
			.toHaveTextContent('This link is no longer valid.');
		const save = screen.getByRole('button', { name: /Set password/ });
		await expect.element(save).toBeDisabled();
		await expect.element(save.getByRole('status')).toHaveTextContent('Saving');
		expect(style(save.element()).height).toBe('52px');
		await expectNoAxeViolations('component');
	});
});

describe('SsoSection', () => {
	it('carries the account screen props: link, busy, linked and error', async () => {
		const onLinkSso = vi.fn();
		const screen = await renderInMain(SsoSection, { ssoLinkAvailable: true, onLinkSso });
		await expect.element(screen.getByRole('heading', { name: 'Single sign-on' })).toBeVisible();
		await screen.getByRole('button', { name: 'Link single sign-on' }).click();
		expect(onLinkSso).toHaveBeenCalledOnce();
		await expectNoAxeViolations('component');

		await screen.rerender({ ssoLinkBusy: true });
		await expect
			.element(screen.getByRole('button', { name: /Link single sign-on/ }))
			.toBeDisabled();
		await screen.rerender({ ssoLinkBusy: false, ssoLinked: true });
		await expect
			.element(screen.getByText('This account is linked to single sign-on.'))
			.toBeVisible();
		await screen.rerender({ ssoLinked: false, ssoLinkError: 'This account is already linked.' });
		await expect
			.element(screen.getByRole('alert'))
			.toHaveTextContent('This account is already linked.');
		await expectNoAxeViolations('component');
	});

	it('wraps Link single sign-on inside its card at 200 % text on a narrow phone, rather than scroll sideways', async () => {
		const screen = await renderInMain(SsoSection, { ssoLinkAvailable: true, onLinkSso: vi.fn() });
		const button = screen.getByRole('button', { name: 'Link single sign-on' }).element();
		const card = button.closest('[data-slot="card"]')!;
		const root = document.documentElement;
		try {
			// 320 px, the narrowest screen WCAG reflows to: the label is wider than the card at 200 %.
			await page.viewport(320, 844);
			root.style.fontSize = '200%';
			expect(button.getBoundingClientRect().right).toBeLessThanOrEqual(
				card.getBoundingClientRect().right
			);
			expect(document.scrollingElement!.scrollWidth).toBeLessThanOrEqual(window.innerWidth);
			expect(button.getBoundingClientRect().height).toBeGreaterThanOrEqual(48);
		} finally {
			root.style.fontSize = '';
			await page.viewport(414, 896);
		}
	});

	it('shows nothing unless linking is available and handled', async () => {
		const screen = await renderInMain(SsoSection, { ssoLinkAvailable: false, onLinkSso: vi.fn() });
		expect(screen.container.textContent?.trim()).toBe('');
		await screen.rerender({ ssoLinkAvailable: true, onLinkSso: undefined });
		expect(screen.container.textContent?.trim()).toBe('');
	});
});
