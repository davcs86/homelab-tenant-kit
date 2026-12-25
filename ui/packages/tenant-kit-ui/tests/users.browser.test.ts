import { beforeEach, describe, expect, it, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import type { ComponentProps } from 'svelte';
import { render } from 'vitest-browser-svelte';
import { SENTENCES, saveFailure, toast } from '../src/lib/index.js';
import UsersScreen from '../src/lib/screens/UsersScreen.svelte';
import { expectNoAxeViolations } from './axe.js';
import ToasterHarness from './fixtures/ToasterHarness.svelte';
import { renderInMain, settled } from './render.js';

const users = [
	{ id: 'u1', username: 'test-admin', roles: ['admin'], disabled: false },
	{ id: 'u2', username: 'test-viewer', roles: ['viewer'], disabled: true }
];
const roles = ['admin', 'viewer'];

type Props = ComponentProps<typeof UsersScreen>;

function callbacks() {
	return {
		onCreate: vi.fn(),
		onDisable: vi.fn(),
		onEnable: vi.fn(),
		onAssign: vi.fn(),
		onRevoke: vi.fn(),
		onResetPassword: vi.fn()
	};
}

/** Opens every user's row: the actions are in it (KIT-01). */
const openRows = () => {
	for (const summary of document.querySelectorAll<HTMLElement>('li summary')) summary.click();
};

async function renderOpen(props: Props) {
	const screen = await renderInMain(UsersScreen, props);
	openRows();
	return screen;
}

const LOCKED_OUT =
	'That change would leave no one able to manage users. Give another user that permission first.';

describe('UsersScreen rows (KIT-01, KIT-17, KIT-33)', () => {
	const summaryOf = (username: string) =>
		[...document.querySelectorAll<HTMLElement>('li summary')].find((el) =>
			el.textContent!.includes(username)
		)!;
	const rowOf = (username: string) => summaryOf(username).closest('details')!;

	it('a closed row says who, with which roles, and only Disabled as a status; the list is one card in the left column', async () => {
		const screen = await renderInMain(UsersScreen, {
			users: [
				{ ...users[0], roles: ['admin', 'viewer'], sso: true },
				users[1],
				{ id: 'u3', username: 'test-none', roles: [], disabled: false }
			],
			roles,
			...callbacks()
		});
		const list = screen.getByRole('list', { name: 'Users' });
		expect(list.element().closest('[data-slot="page-main"]')).not.toBeNull();
		const text = (username: string) => summaryOf(username).textContent!.replace(/\s+/g, ' ').trim();
		expect(text('test-admin')).toBe('test-admin admin, viewer Single sign-on');
		expect(text('test-viewer')).toBe('test-viewer viewer Disabled');
		expect(text('test-none')).toBe('test-none No roles');
		expect(summaryOf('test-none').getBoundingClientRect().height).toBeGreaterThanOrEqual(60);
		await expect
			.element(screen.getByRole('button', { name: 'Disable test-admin' }))
			.not.toBeInTheDocument();
		// No card stands in the card.
		expect(getComputedStyle(rowOf('test-none')).borderWidth).toBe('0px');
		await expectNoAxeViolations();
	});

	for (const [width, size] of [
		[360, ''],
		[390, '200%'],
		[1280, '']
	] as const) {
		it(`an open row holds that user's actions, all in view, at ${width} px ${size}`, async () => {
			await page.viewport(width, 800);
			document.documentElement.style.fontSize = size;
			try {
				const screen = await renderInMain(UsersScreen, {
					users: [
						{ ...users[0], username: 'a-user-with-a-long-name-of-its-own', sso: true },
						users[1]
					],
					roles,
					onUnlink: vi.fn(),
					relinkHref: () => '/relink',
					...callbacks()
				});
				summaryOf('a-user-with').click();
				const disable = screen.getByRole('button', { name: /^Disable a-user-with/ });
				await expect.element(disable).toBeVisible();
				const card = screen.getByRole('list', { name: 'Users' }).element().getBoundingClientRect();
				const actions = [...rowOf('a-user-with').querySelectorAll<HTMLElement>('button, a')];
				expect(actions.map((el) => el.textContent!.trim())).toEqual([
					'Roles',
					'Reset password',
					'Change single sign-on',
					'Unlink single sign-on',
					'Disable'
				]);
				for (const el of actions) {
					const box = el.getBoundingClientRect();
					expect(box.height).toBeGreaterThanOrEqual(48);
					expect(box.left).toBeGreaterThanOrEqual(card.left);
					expect(box.right).toBeLessThanOrEqual(card.right);
				}
				expect(document.documentElement.scrollWidth).toBe(width);
				await expectNoAxeViolations();
			} finally {
				document.documentElement.style.fontSize = '';
				await page.viewport(414, 896);
			}
		});
	}

	it('a refused Disable is said in its row, above the buttons, and the row comes into view', async () => {
		const many = Array.from({ length: 30 }, (_, i) => ({
			id: `m${i}`,
			username: `test-${i}-user`,
			roles: [],
			disabled: false
		}));
		const screen = await renderInMain(UsersScreen, { users: many, roles, ...callbacks() });
		for (const refusal of [
			{ refusedId: 'm25', lockedOut: true, said: LOCKED_OUT },
			{
				refusedId: 'm2',
				disableError: 'Could not reach the app.',
				said: 'Could not reach the app.'
			},
			{ refusedId: 'm28', enableError: 'The change failed', said: 'The change failed' },
			// What saveFailure returned, with the step it offers.
			{
				refusedId: 'm9',
				disableError: saveFailure(
					{ type: 'error', status: 401, error: { status: 401, message: '' } },
					true
				),
				said: `Couldn’t save. ${SENTENCES.signedOut} Sign in`
			}
		]) {
			const { said, ...props } = refusal;
			await screen.rerender({ lockedOut: false, disableError: undefined, enableError: undefined });
			await expect.element(screen.getByRole('alert')).not.toBeInTheDocument();
			await screen.rerender(props);
			const alert = screen.getByRole('alert');
			await expect.element(alert).toHaveTextContent(said);
			const row = rowOf(many[Number(refusal.refusedId.slice(1))].username);
			expect(row.contains(alert.element())).toBe(true);
			expect(alert.element().compareDocumentPosition(row.querySelector('button')!)).toBe(
				Node.DOCUMENT_POSITION_FOLLOWING
			);
			await expect.element(alert).toBeInViewport({ ratio: 1 });
		}
		await expect
			.element(screen.getByRole('alert').getByRole('link', { name: 'Sign in' }))
			.toBeVisible();
	});

	it('an open row stays open when the list is loaded again, and one that was closed stays closed', async () => {
		const screen = await renderInMain(UsersScreen, { users, roles, ...callbacks() });
		// The browser tells of a toggle a task after the click.
		const toggle = () =>
			new Promise((told) => {
				rowOf('test-admin').addEventListener('toggle', told, { once: true });
				summaryOf('test-admin').click();
			});
		await toggle();
		await screen.rerender({ users: users.map((u) => ({ ...u, disabled: true })) });
		await expect.element(screen.getByRole('button', { name: 'Enable test-admin' })).toBeVisible();
		expect(rowOf('test-viewer').open).toBe(false);
		await toggle();
		await screen.rerender({ users: users.map((u) => ({ ...u })) });
		expect(rowOf('test-admin').open).toBe(false);
	});

	it('the answer to a post without JavaScript arrives with that row open', async () => {
		await renderInMain(UsersScreen, {
			users,
			roles,
			refusedId: 'u1',
			lockedOut: true,
			...callbacks()
		});
		expect(rowOf('test-admin').open).toBe(true);
		expect(rowOf('test-viewer').open).toBe(false);
	});

	it('what the Roles sheet refused is not said again in the row when the sheet closes', async () => {
		const screen = await renderOpen({ users, roles, refusedId: 'u1', ...callbacks() });
		await screen.getByRole('button', { name: 'Edit roles for test-admin' }).click();
		const sheet = page.getByRole('dialog', { name: 'Roles for test-admin' });
		await sheet.getByRole('checkbox', { name: 'admin' }).click();
		await screen.rerender({ lockedOut: true });
		await expect.element(sheet.getByRole('alert')).toHaveTextContent(LOCKED_OUT);
		await sheet.getByRole('button', { name: 'Done' }).click();
		await expect.element(sheet).not.toBeInTheDocument();
		expect(page.getByRole('alert').elements()).toEqual([]);

		// A refused Disable is the row's, also in an app that leaves lockedOut true in between.
		await screen.getByRole('button', { name: 'Disable test-admin' }).click();
		await vi.waitFor(() =>
			expect(rowOf('test-admin').querySelector('[role=alert]')?.textContent).toContain(LOCKED_OUT)
		);
	});

	it('a refusal without its user, or about one who is gone, stays above the list', async () => {
		const screen = await renderInMain(UsersScreen, {
			users,
			roles,
			lockedOut: true,
			...callbacks()
		});
		const alert = screen.getByRole('alert');
		await expect.element(alert).toHaveTextContent(LOCKED_OUT);
		expect(alert.element().closest('li')).toBeNull();
		await screen.rerender({ refusedId: 'gone' });
		await expect.element(alert).toHaveTextContent(LOCKED_OUT);
	});
});

describe('UsersScreen', () => {
	it('renders the users from props and passes axe', async () => {
		const screen = await renderOpen({ users, roles, ...callbacks() });
		await expect.element(screen.getByRole('heading', { level: 1, name: 'Users' })).toBeVisible();
		expect(document.querySelectorAll('li details')).toHaveLength(2);
		await expectNoAxeViolations();
	});

	it('without local accounts offers only enabling and disabling', async () => {
		const cb = callbacks();
		const screen = await renderOpen({
			users,
			roles,
			localAccounts: false,
			...cb
		});
		await expect.element(screen.getByRole('button', { name: 'Disable test-admin' })).toBeVisible();
		for (const name of ['Add user', 'Edit roles for test-admin', 'Reset password for test-admin']) {
			expect(screen.getByRole('button', { name }).elements()).toHaveLength(0);
		}
		await expectNoAxeViolations();
	});

	// Kit v1.5.4: with no Add user, the screen says where people are added instead.
	it('says where people are added only when it cannot add them', async () => {
		const note = 'People are added in the directory.';
		const without = await renderOpen({
			users,
			roles,
			localAccounts: false,
			directoryNote: note,
			...callbacks()
		});
		const heading = without.getByRole('heading', { level: 1, name: 'Users' });
		await expect.element(without.getByText(note, { exact: true })).toBeVisible();
		expect(heading.element().closest('header')!.textContent).toContain(note);
		await expectNoAxeViolations();
		without.unmount();

		const local = await renderOpen({
			users,
			roles,
			directoryNote: note,
			...callbacks()
		});
		await expect.element(local.getByRole('button', { name: 'Add user' })).toBeVisible();
		await expect.element(local.getByText(note)).not.toBeInTheDocument();
	});

	it('disables an active user and enables a disabled one', async () => {
		const cb = callbacks();
		const screen = await renderOpen({ users, roles, ...cb });
		await screen.getByRole('button', { name: 'Disable test-admin' }).click();
		await screen.getByRole('button', { name: 'Enable test-viewer' }).click();
		expect(cb.onDisable).toHaveBeenCalledExactlyOnceWith('u1');
		expect(cb.onEnable).toHaveBeenCalledExactlyOnceWith('u2');
	});

	it('assigns and revokes roles from the roles dialog, by keyboard', async () => {
		const cb = callbacks();
		const screen = await renderOpen({ users, roles, ...cb });
		await screen.getByRole('button', { name: 'Edit roles for test-admin' }).click();
		const dialog = screen.getByRole('dialog', { name: 'Roles for test-admin' });
		await expect.element(dialog).toBeVisible();
		await expect.element(dialog.getByRole('checkbox', { name: 'admin' })).toBeChecked();
		await expectNoAxeViolations();
		await dialog.getByRole('checkbox', { name: 'viewer' }).click();
		await dialog.getByRole('checkbox', { name: 'admin' }).click();
		expect(cb.onAssign).toHaveBeenCalledExactlyOnceWith({ id: 'u1', role: 'viewer' });
		expect(cb.onRevoke).toHaveBeenCalledExactlyOnceWith({ id: 'u1', role: 'admin' });
		await userEvent.keyboard('{Escape}');
		await expect.element(dialog).not.toBeInTheDocument();
	});

	it('creates a user with a password entered twice', async () => {
		const cb = callbacks();
		const screen = await renderOpen({ users, roles, ...cb });
		await screen.getByRole('button', { name: 'Add user' }).click();
		const dialog = screen.getByRole('dialog', { name: 'Add user' });
		await expect
			.element(dialog.getByLabelText('Password', { exact: true }))
			.toHaveAttribute('autocomplete', 'new-password');
		await expectNoAxeViolations();
		await dialog.getByLabelText('Username').fill('test-new');
		await dialog.getByLabelText('Password', { exact: true }).fill('pass-1');
		await dialog.getByLabelText('Repeat the password').fill('pass-2');
		await dialog.getByRole('checkbox', { name: 'viewer' }).click();
		await dialog.getByRole('button', { name: 'Add user' }).click();
		expect(cb.onCreate).not.toHaveBeenCalled();
		await expect
			.element(dialog.getByLabelText('Repeat the password'))
			.toHaveAttribute('aria-invalid', 'true');
		await expect
			.element(dialog.getByLabelText('Repeat the password'))
			.toHaveAccessibleDescription('The passwords do not match');

		await dialog.getByLabelText('Repeat the password').fill('pass-1');
		await dialog.getByRole('button', { name: 'Add user' }).click();
		expect(cb.onCreate).toHaveBeenCalledExactlyOnceWith({
			username: 'test-new',
			password: 'pass-1',
			roles: ['viewer']
		});
		await expect.element(dialog).toBeVisible();
	});

	it('resets a password', async () => {
		const cb = callbacks();
		const screen = await renderOpen({ users, roles, ...cb });
		await screen.getByRole('button', { name: 'Reset password for test-viewer' }).click();
		const dialog = screen.getByRole('dialog', { name: 'Reset password for test-viewer' });
		await expect
			.element(dialog.getByLabelText('New password'))
			.toHaveAttribute('autocomplete', 'new-password');
		await expectNoAxeViolations();
		await dialog.getByLabelText('New password').fill('pass-3');
		await dialog.getByLabelText('Repeat the new password').fill('pass-3');
		await dialog.getByRole('button', { name: 'Reset password' }).click();
		expect(cb.onResetPassword).toHaveBeenCalledExactlyOnceWith({ id: 'u2', password: 'pass-3' });
	});

	it('shows the error and the busy state', async () => {
		const cb = callbacks();
		const screen = await renderOpen({
			users,
			roles,
			disableError: 'The user could not be disabled.',
			...cb
		});
		await expect
			.element(screen.getByRole('alert'))
			.toHaveTextContent('The user could not be disabled.');
		await expectNoAxeViolations();

		await screen.rerender({ disableError: undefined, busy: true });
		await expect.element(screen.getByRole('status')).toHaveTextContent('Working');
		await expect.element(screen.getByRole('button', { name: 'Disable test-admin' })).toBeDisabled();
		await expect.element(screen.getByRole('button', { name: 'Add user' })).toBeDisabled();
		await expectNoAxeViolations();
	});

	it('shows each error with its own action only', async () => {
		const screen = await renderOpen({
			users,
			roles,
			disableError: 'Disable failed.',
			...callbacks()
		});
		await expect.element(screen.getByText('Disable failed.')).toBeVisible();
		await screen.getByRole('button', { name: 'Add user' }).click();
		const create = screen.getByRole('dialog', { name: 'Add user' });
		await expect.element(create).toBeVisible();
		expect(create.getByRole('alert').elements()).toHaveLength(0);
		await screen.rerender({ disableError: undefined, createError: 'Create failed.' });
		await expect.element(create.getByRole('alert')).toHaveTextContent('Create failed.');
		await expectNoAxeViolations();
		await userEvent.keyboard('{Escape}');
		await expect.element(create).not.toBeInTheDocument();
		await expect.element(screen.getByText('Create failed.')).not.toBeInTheDocument();

		await screen.rerender({ createError: undefined, assignError: 'Assign failed.' });
		await expect.element(screen.getByText('Assign failed.')).not.toBeInTheDocument();
		await screen.getByRole('button', { name: 'Edit roles for test-admin' }).click();
		const rolesDialog = screen.getByRole('dialog', { name: 'Roles for test-admin' });
		await expect.element(rolesDialog.getByRole('alert')).toHaveTextContent('Assign failed.');
		await screen.rerender({ assignError: undefined, revokeError: 'Revoke failed.' });
		await expect.element(rolesDialog.getByRole('alert')).toHaveTextContent('Revoke failed.');
		await userEvent.keyboard('{Escape}');

		await screen.rerender({ revokeError: undefined, enableError: 'Enable failed.' });
		await screen.getByRole('button', { name: 'Reset password for test-viewer' }).click();
		const reset = screen.getByRole('dialog', { name: 'Reset password for test-viewer' });
		await expect.element(reset).toBeVisible();
		expect(reset.getByRole('alert').elements()).toHaveLength(0);
	});

	it('shows the lock-out refusal as its own message, where the change was made', async () => {
		const screen = await renderOpen({
			users,
			roles,
			lockedOut: true,
			...callbacks()
		});
		const message =
			'That change would leave no one able to manage users. Give another user that permission first.';
		await expect.element(screen.getByRole('alert')).toHaveTextContent(message);
		await expectNoAxeViolations();
		await screen.getByRole('button', { name: 'Edit roles for test-admin' }).click();
		const rolesDialog = screen.getByRole('dialog', { name: 'Roles for test-admin' });
		await expect.element(rolesDialog.getByRole('alert')).toHaveTextContent(message);
		await expectNoAxeViolations();
		await screen.rerender({ lockedOut: false });
		expect(rolesDialog.getByRole('alert').elements()).toHaveLength(0);
	});

	it('a failed create keeps the dialog open with every field; success closes and clears it', async () => {
		const cb = callbacks();
		const screen = await renderOpen({ users, roles, ...cb });
		await screen.getByRole('button', { name: 'Add user' }).click();
		const dialog = screen.getByRole('dialog', { name: 'Add user' });
		await dialog.getByLabelText('Username').fill('test-new');
		await dialog.getByLabelText('Password', { exact: true }).fill('pass-1');
		await dialog.getByLabelText('Repeat the password').fill('pass-1');
		await dialog.getByRole('checkbox', { name: 'viewer' }).click();
		await dialog.getByRole('button', { name: 'Add user' }).click();
		expect(cb.onCreate).toHaveBeenCalledOnce();

		await screen.rerender({ busy: true });
		await expect.element(dialog.getByRole('button', { name: 'Add user' })).toBeDisabled();
		await screen.rerender({ busy: false, createError: 'That username is taken.' });
		await expect.element(dialog).toBeVisible();
		await expect.element(dialog.getByRole('alert')).toHaveTextContent('That username is taken.');
		await expect.element(dialog.getByLabelText('Username')).toHaveValue('test-new');
		await expect.element(dialog.getByLabelText('Password', { exact: true })).toHaveValue('pass-1');
		await expect.element(dialog.getByLabelText('Repeat the password')).toHaveValue('pass-1');
		await expect.element(dialog.getByRole('checkbox', { name: 'viewer' })).toBeChecked();
		await expectNoAxeViolations();

		await screen.rerender({ createError: undefined, created: true });
		await expect.element(dialog).not.toBeInTheDocument();
		await screen.rerender({ created: false });
		await screen.getByRole('button', { name: 'Add user' }).click();
		const again = screen.getByRole('dialog', { name: 'Add user' });
		await expect.element(again.getByLabelText('Username')).toHaveValue('');
		await expect.element(again.getByLabelText('Password', { exact: true })).toHaveValue('');
		await expect.element(again.getByRole('checkbox', { name: 'viewer' })).not.toBeChecked();
	});

	it('a failed reset keeps the dialog open with both passwords; success closes it', async () => {
		const cb = callbacks();
		const screen = await renderOpen({ users, roles, ...cb });
		await screen.getByRole('button', { name: 'Reset password for test-viewer' }).click();
		const dialog = screen.getByRole('dialog', { name: 'Reset password for test-viewer' });
		await dialog.getByLabelText('New password').fill('pass-3');
		await dialog.getByLabelText('Repeat the new password').fill('pass-3');
		await dialog.getByRole('button', { name: 'Reset password' }).click();
		expect(cb.onResetPassword).toHaveBeenCalledOnce();

		await screen.rerender({ resetPasswordError: 'The password is too short.' });
		await expect.element(dialog).toBeVisible();
		await expect.element(dialog.getByRole('alert')).toHaveTextContent('The password is too short.');
		await expect.element(dialog.getByLabelText('New password')).toHaveValue('pass-3');
		await expect.element(dialog.getByLabelText('Repeat the new password')).toHaveValue('pass-3');

		await screen.rerender({ resetPasswordError: undefined, passwordReset: true });
		await expect.element(dialog).not.toBeInTheDocument();
	});

	it('a role checkbox follows the users prop, not the click', async () => {
		const cb = callbacks();
		const screen = await renderOpen({ users, roles, ...cb });
		await screen.getByRole('button', { name: 'Edit roles for test-admin' }).click();
		const dialog = screen.getByRole('dialog', { name: 'Roles for test-admin' });
		const viewer = dialog.getByRole('checkbox', { name: 'viewer' });
		await viewer.click();
		await expect.element(viewer).not.toBeChecked();
		await viewer.click();
		expect(cb.onAssign).toHaveBeenCalledTimes(2);
		expect(cb.onAssign).toHaveBeenNthCalledWith(2, { id: 'u1', role: 'viewer' });
		expect(cb.onRevoke).not.toHaveBeenCalled();

		await screen.rerender({
			users: [{ ...users[0], roles: ['admin', 'viewer'] }, users[1]]
		});
		await expect.element(viewer).toBeChecked();
	});

	it('a role says what it allows where it is given, and keeps its name (KIT-32)', async () => {
		const cb = callbacks();
		const described = [{ name: 'admin', description: 'Manages people' }, { name: 'viewer' }];
		const screen = await renderOpen({ users, roles: described, ...cb });
		await screen.getByRole('button', { name: 'Edit roles for test-viewer' }).click();
		const sheet = screen.getByRole('dialog', { name: 'Roles for test-viewer' });
		const admin = sheet.getByRole('checkbox', { name: 'admin', exact: true });
		await expect.element(admin).toHaveAccessibleDescription('Manages people');
		await expect.element(sheet.getByText('Manages people')).toBeVisible();
		await expect
			.element(sheet.getByRole('checkbox', { name: 'viewer', exact: true }))
			.toHaveAccessibleDescription('');
		await expectNoAxeViolations();
		await sheet.getByText('Manages people').click();
		expect(cb.onAssign).toHaveBeenCalledExactlyOnceWith({ id: 'u2', role: 'admin' });
		await sheet.getByRole('button', { name: 'Done' }).click();

		await screen.getByRole('button', { name: 'Add user' }).click();
		const add = screen.getByRole('dialog', { name: 'Add user' });
		await expect
			.element(add.getByRole('checkbox', { name: 'admin', exact: true }))
			.toHaveAccessibleDescription('Manages people');
	});

	it('a long role stays in its sheet at 200 % text on a phone', async () => {
		const long = [{ name: 'notification_administrator' }];
		await page.viewport(360, 800);
		document.documentElement.style.fontSize = '200%';
		try {
			const screen = await renderOpen({ users, roles: long, ...callbacks() });
			for (const [opens, name] of [
				['Edit roles for test-viewer', 'Roles for test-viewer'],
				['Add user', 'Add user']
			]) {
				await screen.getByRole('button', { name: opens }).click();
				const sheet = screen.getByRole('dialog', { name });
				const role = sheet.getByRole('checkbox', { name: 'notification_administrator' });
				const row = role.element().closest('label')!.getBoundingClientRect();
				expect(row.width).toBeLessThan(sheet.element().getBoundingClientRect().width);
				expect(sheet.element().scrollWidth).toBe(sheet.element().clientWidth);
				await userEvent.keyboard('{Escape}');
				await expect.element(sheet).not.toBeInTheDocument();
			}
		} finally {
			document.documentElement.style.fontSize = '';
			await page.viewport(414, 896);
		}
	});

	it('with no users, an empty state holds the one Add user (KIT-18)', async () => {
		const screen = await renderOpen({ users: [], roles, ...callbacks() });
		await expect.element(screen.getByText('No users yet')).toBeVisible();
		await expect.element(screen.getByRole('list', { name: 'Users' })).not.toBeInTheDocument();
		const add = screen.getByRole('button', { name: 'Add user' });
		expect(add.elements()).toHaveLength(1);
		expect(add.element().closest('[data-slot="empty-state"]')).not.toBeNull();
		await expectNoAxeViolations();
		await add.click();
		await expect.element(screen.getByRole('dialog', { name: 'Add user' })).toBeVisible();
		await userEvent.keyboard('{Escape}');

		await screen.rerender({ addUserHref: '/admin/users/new' });
		await expect
			.element(screen.getByRole('link', { name: 'Add user' }))
			.toHaveAttribute('data-drawer', 'Add user');
		await screen.rerender({ localAccounts: false });
		await expect.element(screen.getByText('No users yet')).toBeVisible();
		await expect.element(screen.getByRole('link', { name: 'Add user' })).not.toBeInTheDocument();
	});

	it('passwords leave the reset dialog when it closes on success', async () => {
		const screen = await renderOpen({ users, roles, ...callbacks() });
		const open = () =>
			screen.getByRole('button', { name: 'Reset password for test-viewer' }).click();
		await open();
		const dialog = screen.getByRole('dialog', { name: 'Reset password for test-viewer' });
		await dialog.getByLabelText('New password').fill('pass-3');
		await dialog.getByLabelText('Repeat the new password').fill('pass-3');
		await dialog.getByRole('button', { name: 'Reset password' }).click();
		await screen.rerender({ passwordReset: true });
		await expect.element(dialog).not.toBeInTheDocument();
		await screen.rerender({ passwordReset: false });
		await open();
		await expect.element(dialog.getByLabelText('New password')).toHaveValue('');
		await expect.element(dialog.getByLabelText('Repeat the new password')).toHaveValue('');
		expect(document.body.innerHTML).not.toContain('pass-3');
	});

	for (const how of ['Escape', 'the close button']) {
		it(`passwords leave the add user dialog when it is dismissed with ${how}`, async () => {
			const screen = await renderOpen({ users, roles, ...callbacks() });
			await screen.getByRole('button', { name: 'Add user' }).click();
			const dialog = screen.getByRole('dialog', { name: 'Add user' });
			await dialog.getByLabelText('Password', { exact: true }).fill('pass-4');
			await dialog.getByLabelText('Repeat the password').fill('pass-4');
			if (how === 'Escape') await userEvent.keyboard('{Escape}');
			else await dialog.getByRole('button', { name: 'Close' }).click();
			await expect.element(dialog).not.toBeInTheDocument();
			await screen.getByRole('button', { name: 'Add user' }).click();
			await expect.element(dialog.getByLabelText('Password', { exact: true })).toHaveValue('');
			await expect.element(dialog.getByLabelText('Repeat the password')).toHaveValue('');
		});
	}
});

describe('UsersScreen with its pages', () => {
	const pages = {
		addUserHref: '/admin/users/new',
		resetPasswordHref: (id: string) => `/admin/users/${id}/password`
	};

	it('Add user and Reset password are links that open their pages in a sheet', async () => {
		const screen = await renderOpen({ users, roles, ...pages, ...callbacks() });
		const add = screen.getByRole('link', { name: 'Add user' });
		await expect.element(add).toHaveAttribute('href', '/admin/users/new');
		await expect.element(add).toHaveAttribute('data-drawer', 'Add user');
		const reset = screen.getByRole('link', { name: 'Reset password for test-viewer' });
		await expect.element(reset).toHaveAttribute('href', '/admin/users/u2/password');
		await expect.element(reset).toHaveAttribute('data-drawer', 'Reset password for test-viewer');
		expect(screen.getByRole('button', { name: 'Add user' }).elements()).toHaveLength(0);
		expect(
			screen.getByRole('button', { name: 'Reset password for test-viewer' }).elements()
		).toHaveLength(0);
		expect(add.element().getBoundingClientRect().height).toBe(48);
		await expectNoAxeViolations();
	});

	it('without local accounts there is no Add user and no Reset password link', async () => {
		const screen = await renderOpen({
			users,
			roles,
			localAccounts: false,
			...pages,
			...callbacks()
		});
		await expect.element(screen.getByRole('button', { name: 'Disable test-admin' })).toBeVisible();
		for (const name of ['Add user', 'Reset password for test-admin']) {
			expect(screen.getByRole('link', { name }).elements()).toHaveLength(0);
		}
	});
});

describe('UsersScreen without JavaScript', () => {
	it('Disable and Enable are forms that post the user to their actions', async () => {
		const screen = await renderOpen({ users, roles, ...callbacks() });
		const form = (name: string) => screen.getByRole('button', { name }).element().closest('form')!;
		const disable = form('Disable test-admin');
		expect(disable.method).toBe('post');
		expect(disable.getAttribute('action')).toBe('?/disable');
		expect(Object.fromEntries(new FormData(disable))).toEqual({ id: 'u1' });
		expect(form('Enable test-viewer').getAttribute('action')).toBe('?/enable');

		await screen.rerender({ formActions: { disable: '/users?/off', enable: '/users?/on' } });
		expect(form('Disable test-admin').getAttribute('action')).toBe('/users?/off');
		expect(form('Enable test-viewer').getAttribute('action')).toBe('/users?/on');
	});

	it('a disable that went through shows with Undo, a form that enables the user', async () => {
		const screen = await renderOpen({
			users: [{ ...users[0], disabled: true }, users[1]],
			roles,
			toggled: { id: 'u1', disabled: true },
			...callbacks()
		});
		await expect
			.element(screen.getByRole('status'))
			.toMatchTextContent(/^test-admin disabled Undo$/);
		const undo = screen.getByRole('button', { name: 'Undo' });
		const form = undo.element().closest('form')!;
		expect(form.getAttribute('action')).toBe('?/enable');
		expect(Object.fromEntries(new FormData(form))).toEqual({ id: 'u1' });
		await expectNoAxeViolations();

		// An answer the users prop no longer shows (the user was enabled since) is not shown.
		await screen.rerender({ users });
		await expect.element(screen.getByRole('status')).not.toBeInTheDocument();
	});
});

describe('UsersScreen disable and enable', () => {
	beforeEach(() => {
		toast.dismiss();
	});

	it('once the users prop shows a disable, a toast says so with Undo, which enables the user', async () => {
		await render(ToasterHarness);
		const cb = callbacks();
		const screen = render(UsersScreen, { users, roles, ...cb });
		await screen;
		openRows();
		await (await screen).getByRole('button', { name: 'Disable test-admin' }).click();
		expect(cb.onDisable).toHaveBeenCalledExactlyOnceWith('u1');
		expect(cb.onEnable).not.toHaveBeenCalled();
		const disabled = page.getByRole('listitem').filter({ hasText: /test-admin disabled(?!\.)/ });
		await expect.element(disabled).not.toBeInTheDocument();

		await (await screen).rerender({ users: [{ ...users[0], disabled: true }, users[1]] });
		await expect.element(disabled).toBeVisible();
		await disabled.getByRole('button', { name: 'Undo' }).click();
		expect(cb.onEnable).toHaveBeenCalledExactlyOnceWith('u1');

		await (await screen).rerender({ users });
		const enabled = page.getByRole('listitem').filter({ hasText: /test-admin enabled(?!\.)/ });
		await expect.element(enabled).toBeVisible();
		// An undo's toast offers no further Undo.
		expect(enabled.getByRole('button', { name: 'Undo' }).elements()).toHaveLength(0);
	});

	it('a callback that tells the outcome makes the toast itself, before the list has loaded (KIT-67)', async () => {
		await render(ToasterHarness);
		const last = { id: 'u8', username: 'test-told', roles: ['admin'], disabled: false };
		const cb = {
			...callbacks(),
			onDisable: vi.fn().mockResolvedValueOnce(false).mockResolvedValue(true),
			onEnable: vi.fn().mockResolvedValue(true)
		};
		const screen = await render(UsersScreen, { users: [last], roles, ...cb });
		openRows();
		const disable = screen.getByRole('button', { name: 'Disable test-told' });
		const said = page.getByRole('listitem').filter({ hasText: /test-told (dis|en)abled/ });
		// Not stored: no toast, also not when the list shows it later.
		await disable.click();
		await screen.rerender({ users: [{ ...last, disabled: true }] });
		await screen.rerender({ users: [last] });
		expect(said.elements()).toHaveLength(0);
		await disable.click();
		await expect.element(said).toMatchTextContent(/^test-told disabled/);
		await said.getByRole('button', { name: 'Undo' }).dblClick();
		expect(cb.onEnable).toHaveBeenCalledExactlyOnceWith('u8');
		await expect.element(said.filter({ hasText: 'enabled' })).toBeVisible();
	});
	it('an Undo sent before the list has loaded tells nothing until its own answer', async () => {
		await render(ToasterHarness);
		const last = { id: 'u7', username: 'test-early', roles: ['admin'], disabled: false };
		let answer: (stored: boolean) => void = () => {};
		const onEnable = () => new Promise<boolean>((resolve) => (answer = resolve));
		const cb = { ...callbacks(), onDisable: vi.fn().mockResolvedValue(true), onEnable };
		const screen = await render(UsersScreen, { users: [last], roles, ...cb });
		openRows();
		await screen.getByRole('button', { name: 'Disable test-early' }).click();
		const said = (words: string) => page.getByRole('listitem').filter({ hasText: words });
		await said('test-early disabled').getByRole('button', { name: 'Undo' }).click();
		// Still the list from before Disable, which already shows what the Undo asks for.
		await screen.rerender({ users: [{ ...last }] });
		await new Promise((resolve) => setTimeout(resolve, 50));
		expect(said('test-early enabled').elements()).toHaveLength(0);
		answer(false);
		await screen.rerender({ users: [{ ...last, disabled: true }] });
		await screen.rerender({ users: [{ ...last }] });
		await new Promise((resolve) => setTimeout(resolve, 50));
		expect(said('test-early enabled').elements()).toHaveLength(0);
	});
	it('the keyboard keeps its place: on the pressed button, and there again after Undo', async () => {
		await render(ToasterHarness);
		const last = { id: 'u6', username: 'test-keys', roles: ['admin'], disabled: false };
		const cb = {
			...callbacks(),
			onDisable: vi.fn().mockResolvedValue(true),
			onEnable: vi.fn().mockResolvedValue(true)
		};
		const screen = await render(UsersScreen, { users: [last], roles, ...cb });
		openRows();
		const change = async (disabled: boolean) => {
			await screen.rerender({ busy: true });
			await new Promise((resolve) => setTimeout(resolve, 50));
			await screen.rerender({ busy: false, users: [{ ...last, disabled }] });
			await new Promise((resolve) => setTimeout(resolve, 50));
		};
		(screen.getByRole('button', { name: 'Disable test-keys' }).element() as HTMLElement).focus();
		await userEvent.keyboard('{Enter}');
		await change(true);
		const toggle = screen.getByRole('button', { name: 'Enable test-keys' });
		await expect.element(toggle).toHaveFocus();

		const said = page.getByRole('listitem').filter({ hasText: 'test-keys disabled' });
		(said.getByRole('button', { name: 'Undo' }).element() as HTMLElement).focus();
		await userEvent.keyboard('{Enter}');
		await change(false);
		await expect.element(said).not.toBeInTheDocument();
		await expect.element(screen.getByRole('button', { name: 'Disable test-keys' })).toHaveFocus();
	});
	it('a role box and Unlink keep the focus while the change is saved, and take no second press', async () => {
		const cb = { ...callbacks(), onUnlink: vi.fn() };
		const screen = await renderOpen({ users: [{ ...users[0], sso: true }], roles, ...cb });
		const pressTwice = async (target: HTMLElement, sent: { mock: { calls: unknown[] } }) => {
			target.focus();
			await userEvent.keyboard(' ');
			await screen.rerender({ busy: true });
			await new Promise((resolve) => setTimeout(resolve, 50));
			expect(document.activeElement).toBe(target);
			await userEvent.keyboard(' ');
			expect(sent.mock.calls).toHaveLength(1);
			await screen.rerender({ busy: false });
		};
		await screen.getByRole('button', { name: 'Edit roles for test-admin' }).click();
		const box = page.getByRole('dialog').getByRole('checkbox', { name: 'viewer' });
		await expect.element(box).toBeVisible();
		await pressTwice(box.element() as HTMLElement, cb.onAssign);
		await userEvent.keyboard('{Escape}');
		await expect.element(box).not.toBeInTheDocument();
		await screen.getByRole('button', { name: 'Unlink single sign-on for test-admin' }).click();
		const unlink = page.getByRole('alertdialog').getByRole('button', { name: 'Unlink' });
		await expect.element(unlink).toBeVisible();
		await pressTwice(unlink.element() as HTMLElement, cb.onUnlink);
	});
	it('a refused disable makes no toast', async () => {
		await render(ToasterHarness);
		// A user no other test disables, so no earlier toast can stand in for this one.
		const last = { id: 'u9', username: 'test-last', roles: ['admin'], disabled: false };
		const screen = await render(UsersScreen, { users: [last], roles, ...callbacks() });
		openRows();
		await screen.getByRole('button', { name: 'Disable test-last' }).click();
		await screen.rerender({ lockedOut: true });
		await screen.rerender({ users: [{ ...last, disabled: true }] });
		await expect.element(screen.getByRole('alert')).toMatchTextContent(/would leave no one/);
		toast('Settled');
		await expect.element(page.getByRole('listitem').filter({ hasText: 'Settled' })).toBeVisible();
		expect(
			page.getByRole('listitem').filter({ hasText: 'test-last disabled' }).elements()
		).toHaveLength(0);
	});
});

describe('UsersScreen sheets', () => {
	it('the roles sheet: 44 px rows, a 56 px Done, and focus back on Edit roles when it closes', async () => {
		const screen = await renderOpen({ users, roles, ...callbacks() });
		const edit = screen.getByRole('button', { name: 'Edit roles for test-admin' });
		await edit.click();
		const sheet = screen.getByRole('dialog', { name: 'Roles for test-admin' });
		await expect.element(sheet).toBeVisible();
		await settled(sheet.element());
		for (const role of roles) {
			const row = sheet.getByRole('checkbox', { name: role }).element().closest('label')!;
			expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
		}
		const done = sheet.getByRole('button', { name: 'Done' });
		expect(done.element().getBoundingClientRect().height).toBe(56);
		expect(getComputedStyle(sheet.element()).maxWidth).toBe('480px');
		await done.click();
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(edit).toHaveFocus();

		await edit.click();
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(edit).toHaveFocus();
	});

	it('Add user is a sheet with 56 px Add user and Cancel; Cancel closes it and returns focus', async () => {
		const screen = await renderOpen({ users, roles, ...callbacks() });
		const add = screen.getByRole('button', { name: 'Add user' });
		await add.click();
		const sheet = screen.getByRole('dialog', { name: 'Add user' });
		await expect.element(sheet).toBeVisible();
		await settled(sheet.element());
		for (const name of ['Add user', 'Cancel']) {
			expect(sheet.getByRole('button', { name }).element().getBoundingClientRect().height).toBe(56);
		}
		await sheet.getByRole('button', { name: 'Cancel' }).click();
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(add).toHaveFocus();
	});
});

describe('UsersScreen single sign-on', () => {
	// test-admin signs in with single sign-on; test-viewer does not.
	const ssoUsers = [{ ...users[0], sso: true }, users[1]];
	const relinkHref = (id: string) => `/admin/users/${id}/relink`;
	const CONSEQUENCE =
		'They are signed out and can no longer sign in with single sign-on. If it was their only single sign-on or directory sign-in, they also lose their roles.';

	beforeEach(() => {
		toast.dismiss();
	});

	it('offers Unlink and Change single sign-on only for a user who signs in with it', async () => {
		const screen = await renderOpen({
			users: ssoUsers,
			roles,
			relinkHref,
			localAccounts: false,
			...callbacks(),
			onUnlink: vi.fn()
		});
		const unlink = screen.getByRole('button', { name: 'Unlink single sign-on for test-admin' });
		await expect.element(unlink).toBeVisible();
		await expect.element(unlink).toHaveAttribute('aria-haspopup', 'dialog');
		const change = screen.getByRole('link', { name: 'Change single sign-on for test-admin' });
		await expect.element(change).toHaveAttribute('href', '/admin/users/u1/relink');
		await expect
			.element(change)
			.toHaveAttribute('data-drawer', 'Change single sign-on for test-admin');
		for (const el of [unlink, change]) {
			const box = el.element().getBoundingClientRect();
			expect(box.height).toBeGreaterThanOrEqual(44);
			expect(box.width).toBeGreaterThanOrEqual(44);
		}
		for (const name of [
			'Unlink single sign-on for test-viewer',
			'Change single sign-on for test-viewer'
		]) {
			expect(screen.getByRole('button', { name }).elements()).toHaveLength(0);
			expect(screen.getByRole('link', { name }).elements()).toHaveLength(0);
		}
		await expectNoAxeViolations();
	});

	it('without onUnlink and relinkHref there is neither action', async () => {
		const screen = await renderOpen({ users: ssoUsers, roles, ...callbacks() });
		await expect.element(screen.getByRole('button', { name: 'Disable test-admin' })).toBeVisible();
		expect(
			screen.getByRole('button', { name: 'Unlink single sign-on for test-admin' }).elements()
		).toHaveLength(0);
		expect(
			screen.getByRole('link', { name: 'Change single sign-on for test-admin' }).elements()
		).toHaveLength(0);
	});

	it('Unlink is an alert dialog, the consequence first; Cancel closes it and returns focus', async () => {
		const onUnlink = vi.fn();
		const screen = await renderOpen({
			users: ssoUsers,
			roles,
			...callbacks(),
			onUnlink
		});
		const unlink = screen.getByRole('button', { name: 'Unlink single sign-on for test-admin' });
		await unlink.click();
		const dialog = screen.getByRole('alertdialog', {
			name: 'Unlink single sign-on for test-admin?'
		});
		await expect.element(dialog).toHaveAccessibleDescription(CONSEQUENCE);
		for (const name of ['Cancel', 'Unlink']) {
			const box = dialog
				.getByRole('button', { name, exact: true })
				.element()
				.getBoundingClientRect();
			expect(box.height).toBe(48);
		}
		await expectNoAxeViolations();
		await dialog.getByRole('button', { name: 'Cancel' }).click();
		await expect.element(dialog).not.toBeInTheDocument();
		await expect.element(unlink).toHaveFocus();
		expect(onUnlink).not.toHaveBeenCalled();

		await unlink.click();
		await userEvent.keyboard('{Escape}');
		await expect.element(dialog).not.toBeInTheDocument();
		await expect.element(unlink).toHaveFocus();

		await unlink.click();
		await dialog.getByRole('button', { name: 'Unlink', exact: true }).click();
		expect(onUnlink).toHaveBeenCalledExactlyOnceWith('u1');
		await expect.element(dialog).toBeVisible();
	});

	async function openUnlink(screen: Awaited<ReturnType<typeof render>>) {
		await screen.getByRole('button', { name: 'Unlink single sign-on for test-admin' }).click();
		const dialog = screen.getByRole('alertdialog', {
			name: 'Unlink single sign-on for test-admin?'
		});
		await dialog.getByRole('button', { name: 'Unlink', exact: true }).click();
		return dialog;
	}

	it('a refused unlink stays in its dialog, with its error or the lock-out', async () => {
		const screen = await renderOpen({
			users: ssoUsers,
			roles,
			...callbacks(),
			onUnlink: vi.fn()
		});
		const dialog = await openUnlink(screen);
		await screen.rerender({ unlinkError: 'The change failed' });
		await expect.element(dialog.getByRole('alert')).toHaveTextContent('The change failed');
		await screen.rerender({ unlinkError: undefined, lockedOut: true });
		await expect
			.element(dialog.getByRole('alert'))
			.toHaveTextContent(
				'That change would leave no one able to manage users. Give another user that permission first.'
			);
		// The lock-out shows once, with the change that caused it.
		expect(page.getByRole('alert').elements()).toHaveLength(1);
		await expectNoAxeViolations();
	});

	it('a done unlink closes its dialog with a toast', async () => {
		// The harness is the page's main, as an app shell's is.
		await render(ToasterHarness);
		const screen = await render(UsersScreen, {
			users: ssoUsers,
			roles,
			...callbacks(),
			onUnlink: vi.fn()
		});
		openRows();
		const dialog = await openUnlink(screen);
		await screen.rerender({ unlinked: true });
		await expect.element(dialog).not.toBeInTheDocument();
		await expect
			.element(
				page
					.getByRole('listitem')
					.filter({ hasText: /Single sign-on unlinked for test-admin(?!\.)/ })
			)
			.toBeVisible();

		// unlinked stays true until the next unlink starts: opening another dialog is not taken as done.
		await screen.getByRole('button', { name: 'Unlink single sign-on for test-admin' }).click();
		await expect.element(dialog).toBeVisible();
	});

	it('without JavaScript Unlink posts the user, and confirmUnlink asks on the page', async () => {
		const screen = await renderOpen({
			users: ssoUsers,
			roles,
			...callbacks(),
			onUnlink: () => {}
		});
		const row = screen
			.getByRole('button', { name: 'Unlink single sign-on for test-admin' })
			.element()
			.closest('form')!;
		expect(row.method).toBe('post');
		expect(row.getAttribute('action')).toBe('?/unlink');
		expect(Object.fromEntries(new FormData(row))).toEqual({ id: 'u1', username: 'test-admin' });

		await screen.rerender({
			confirmUnlink: { id: 'u1', username: 'test-admin' },
			unlinkError: 'Unlink failed.'
		});
		const ask = screen.getByRole('group', { name: 'Unlink single sign-on for test-admin?' });
		await expect.element(ask).toMatchTextContent(new RegExp(CONSEQUENCE.replaceAll('.', '\\.')));
		await expect.element(ask.getByRole('alert')).toHaveTextContent('Unlink failed.');
		const confirm = ask
			.getByRole('button', { name: 'Unlink', exact: true })
			.element()
			.closest('form')!;
		expect(confirm.getAttribute('action')).toBe('?/unlink');
		expect(Object.fromEntries(new FormData(confirm))).toEqual({
			id: 'u1',
			username: 'test-admin',
			confirmed: 'yes'
		});
		await expect.element(ask.getByRole('link', { name: 'Cancel' })).toHaveAttribute('href', '?');
		await expectNoAxeViolations();

		await screen.rerender({ formActions: { unlink: '/admin/users?/unlink' } });
		expect(confirm.getAttribute('action')).toBe('/admin/users?/unlink');
	});

	it('an unlink that went through without JavaScript is said on the page', async () => {
		const screen = await renderOpen({
			users: [{ ...ssoUsers[0], sso: false }, users[1]],
			roles,
			...callbacks(),
			onUnlink: () => {},
			unlinkedUsername: 'test-admin'
		});
		await expect
			.element(screen.getByRole('status'))
			.toHaveTextContent('Single sign-on unlinked for test-admin');
		await expectNoAxeViolations();
	});

	it('a save on a page of its own without JavaScript is said on the page (KIT-34)', async () => {
		const screen = await renderInMain(UsersScreen, {
			users,
			roles,
			...callbacks(),
			savedMessage: 'User added'
		});
		await expect.element(screen.getByRole('status')).toHaveTextContent('User added');
		await expectNoAxeViolations();
	});
});
