import { beforeEach, describe, expect, it, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { toast } from '../src/lib/index.js';
import UsersScreen from '../src/lib/screens/UsersScreen.svelte';
import { expectNoAxeViolations } from './axe.js';
import ToasterHarness from './fixtures/ToasterHarness.svelte';
import { renderInMain } from './render.js';

const users = [
	{ id: 'u1', username: 'test-admin', roles: ['admin'], disabled: false },
	{ id: 'u2', username: 'test-viewer', roles: ['viewer'], disabled: true }
];
const roles = ['admin', 'viewer'];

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

describe('UsersScreen', () => {
	it('renders the users from props and passes axe', async () => {
		const screen = await renderInMain(UsersScreen, { users, roles, ...callbacks() });
		await expect.element(screen.getByRole('heading', { level: 1, name: 'Users' })).toBeVisible();
		const rows = screen.getByRole('row');
		expect(rows.elements()).toHaveLength(3);
		const cells = (username: string) =>
			[
				...screen
					.getByRole('rowheader', { name: username, exact: true })
					.element()
					.closest('tr')!
					.querySelectorAll('td')
			]
				.slice(0, 2)
				.map((el) => el.textContent?.trim());
		expect(cells('test-admin')).toEqual(['admin', 'Active']);
		expect(cells('test-viewer')).toEqual(['viewer', 'Disabled']);
		await expectNoAxeViolations();
	});

	it('without local accounts offers only enabling and disabling', async () => {
		const cb = callbacks();
		const screen = await renderInMain(UsersScreen, {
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

	it('disables an active user and enables a disabled one', async () => {
		const cb = callbacks();
		const screen = await renderInMain(UsersScreen, { users, roles, ...cb });
		await screen.getByRole('button', { name: 'Disable test-admin' }).click();
		await screen.getByRole('button', { name: 'Enable test-viewer' }).click();
		expect(cb.onDisable).toHaveBeenCalledExactlyOnceWith('u1');
		expect(cb.onEnable).toHaveBeenCalledExactlyOnceWith('u2');
	});

	it('assigns and revokes roles from the roles dialog, by keyboard', async () => {
		const cb = callbacks();
		const screen = await renderInMain(UsersScreen, { users, roles, ...cb });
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
		const screen = await renderInMain(UsersScreen, { users, roles, ...cb });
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
		await dialog.getByRole('button', { name: 'Create user' }).click();
		expect(cb.onCreate).not.toHaveBeenCalled();
		await expect
			.element(dialog.getByLabelText('Repeat the password'))
			.toHaveAttribute('aria-invalid', 'true');

		await dialog.getByLabelText('Repeat the password').fill('pass-1');
		await dialog.getByRole('button', { name: 'Create user' }).click();
		expect(cb.onCreate).toHaveBeenCalledExactlyOnceWith({
			username: 'test-new',
			password: 'pass-1',
			roles: ['viewer']
		});
		await expect.element(dialog).toBeVisible();
	});

	it('resets a password', async () => {
		const cb = callbacks();
		const screen = await renderInMain(UsersScreen, { users, roles, ...cb });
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
		const screen = await renderInMain(UsersScreen, {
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
		const screen = await renderInMain(UsersScreen, {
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
		const screen = await renderInMain(UsersScreen, {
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
		const screen = await renderInMain(UsersScreen, { users, roles, ...cb });
		await screen.getByRole('button', { name: 'Add user' }).click();
		const dialog = screen.getByRole('dialog', { name: 'Add user' });
		await dialog.getByLabelText('Username').fill('test-new');
		await dialog.getByLabelText('Password', { exact: true }).fill('pass-1');
		await dialog.getByLabelText('Repeat the password').fill('pass-1');
		await dialog.getByRole('checkbox', { name: 'viewer' }).click();
		await dialog.getByRole('button', { name: 'Create user' }).click();
		expect(cb.onCreate).toHaveBeenCalledOnce();

		await screen.rerender({ busy: true });
		await expect.element(dialog.getByRole('button', { name: 'Create user' })).toBeDisabled();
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
		const screen = await renderInMain(UsersScreen, { users, roles, ...cb });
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
		const screen = await renderInMain(UsersScreen, { users, roles, ...cb });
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

	it('says so when there are no users', async () => {
		const screen = await renderInMain(UsersScreen, { users: [], roles, ...callbacks() });
		await expect.element(screen.getByText('No users yet.')).toBeVisible();
		await expect.element(screen.getByRole('table')).not.toBeInTheDocument();
		await expectNoAxeViolations();
	});

	it('passwords leave the reset dialog when it closes on success', async () => {
		const screen = await renderInMain(UsersScreen, { users, roles, ...callbacks() });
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
			const screen = await renderInMain(UsersScreen, { users, roles, ...callbacks() });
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
		const screen = await renderInMain(UsersScreen, { users, roles, ...pages, ...callbacks() });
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
		const screen = await renderInMain(UsersScreen, {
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
		const screen = await renderInMain(UsersScreen, { users, roles, ...callbacks() });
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
		const screen = await renderInMain(UsersScreen, {
			users: [{ ...users[0], disabled: true }, users[1]],
			roles,
			toggled: { id: 'u1', disabled: true },
			...callbacks()
		});
		await expect
			.element(screen.getByRole('status'))
			.toMatchTextContent(/^test-admin disabled\. Undo$/);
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
		await (await screen).getByRole('button', { name: 'Disable test-admin' }).click();
		expect(cb.onDisable).toHaveBeenCalledExactlyOnceWith('u1');
		expect(cb.onEnable).not.toHaveBeenCalled();
		const disabled = page.getByRole('listitem').filter({ hasText: 'test-admin disabled.' });
		await expect.element(disabled).not.toBeInTheDocument();

		await (await screen).rerender({ users: [{ ...users[0], disabled: true }, users[1]] });
		await expect.element(disabled).toBeVisible();
		await disabled.getByRole('button', { name: 'Undo' }).click();
		expect(cb.onEnable).toHaveBeenCalledExactlyOnceWith('u1');

		await (await screen).rerender({ users });
		const enabled = page.getByRole('listitem').filter({ hasText: 'test-admin enabled.' });
		await expect.element(enabled).toBeVisible();
		// An undo's toast offers no further Undo.
		expect(enabled.getByRole('button', { name: 'Undo' }).elements()).toHaveLength(0);
	});

	it('a refused disable makes no toast', async () => {
		await render(ToasterHarness);
		// A user no other test disables, so no earlier toast can stand in for this one.
		const last = { id: 'u9', username: 'test-last', roles: ['admin'], disabled: false };
		const screen = await render(UsersScreen, { users: [last], roles, ...callbacks() });
		await screen.getByRole('button', { name: 'Disable test-last' }).click();
		await screen.rerender({ lockedOut: true });
		await screen.rerender({ users: [{ ...last, disabled: true }] });
		await expect.element(screen.getByRole('alert')).toMatchTextContent(/would leave no one/);
		toast('Settled');
		await expect.element(page.getByRole('listitem').filter({ hasText: 'Settled' })).toBeVisible();
		expect(page.getByRole('listitem').filter({ hasText: 'test-last' }).elements()).toHaveLength(0);
	});
});

describe('UsersScreen sheets', () => {
	it('the roles sheet: 44 px rows, a 56 px Done, and focus back on Edit roles when it closes', async () => {
		const screen = await renderInMain(UsersScreen, { users, roles, ...callbacks() });
		const edit = screen.getByRole('button', { name: 'Edit roles for test-admin' });
		await edit.click();
		const sheet = screen.getByRole('dialog', { name: 'Roles for test-admin' });
		await expect.element(sheet).toBeVisible();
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

	it('Add user is a sheet with 56 px Create user and Cancel; Cancel closes it and returns focus', async () => {
		const screen = await renderInMain(UsersScreen, { users, roles, ...callbacks() });
		const add = screen.getByRole('button', { name: 'Add user' });
		await add.click();
		const sheet = screen.getByRole('dialog', { name: 'Add user' });
		for (const name of ['Create user', 'Cancel']) {
			expect(sheet.getByRole('button', { name }).element().getBoundingClientRect().height).toBe(56);
		}
		await sheet.getByRole('button', { name: 'Cancel' }).click();
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(add).toHaveFocus();
	});
});
