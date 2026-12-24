import { createRawSnippet } from 'svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { Toaster, toast } from '../src/lib/index.js';
import AccountScreen from '../src/lib/screens/AccountScreen.svelte';
import { expectNoAxeViolations } from './axe.js';
import { renderInMain } from './render.js';

const user = { username: 'test-user', roles: ['admin', 'viewer'] };

async function fillPasswords(
	screen: Awaited<ReturnType<typeof renderInMain>>,
	current: string,
	next: string,
	repeat: string
) {
	await screen.getByLabelText('Current password').fill(current);
	await screen.getByLabelText('New password').fill(next);
	await screen.getByLabelText('Repeat the new password').fill(repeat);
	await screen.getByRole('button', { name: 'Change password' }).click();
}

beforeEach(() => {
	toast.dismiss();
});

describe('AccountScreen', () => {
	it('renders the user and roles from props and passes axe', async () => {
		const screen = await renderInMain(AccountScreen, { user, onChangePassword: () => {} });
		await expect.element(screen.getByRole('heading', { level: 1, name: 'Account' })).toBeVisible();
		await expect.element(screen.getByText('Signed in as test-user')).toBeVisible();
		const roles = screen.getByRole('list', { name: 'Roles' }).getByRole('listitem');
		expect(roles.elements().map((el) => el.textContent?.trim())).toEqual(['admin', 'viewer']);
		await expect
			.element(screen.getByLabelText('Current password'))
			.toHaveAttribute('autocomplete', 'current-password');
		await expect
			.element(screen.getByLabelText('New password'))
			.toHaveAttribute('autocomplete', 'new-password');
		await expect
			.element(screen.getByLabelText('Repeat the new password'))
			.toHaveAttribute('autocomplete', 'new-password');
		await expectNoAxeViolations();
	});

	it('submits current and next through onChangePassword', async () => {
		const onChangePassword = vi.fn();
		const screen = await renderInMain(AccountScreen, { user, onChangePassword });
		await fillPasswords(screen, 'old-pass', 'a-new-password-1', 'a-new-password-1');
		expect(onChangePassword).toHaveBeenCalledExactlyOnceWith({
			current: 'old-pass',
			next: 'a-new-password-1'
		});
	});

	it('a mismatched repeat is an error on that field, announced, and nothing is submitted', async () => {
		const onChangePassword = vi.fn();
		const screen = await renderInMain(AccountScreen, { user, onChangePassword });
		await fillPasswords(screen, 'old-pass', 'a-new-password-1', 'a-new-password-2');
		expect(onChangePassword).not.toHaveBeenCalled();
		const repeat = screen.getByLabelText('Repeat the new password');
		await expect.element(repeat).toHaveAttribute('aria-invalid', 'true');
		await expect.element(repeat).toHaveAccessibleDescription('The passwords do not match');
		await expect.element(repeat).toHaveFocus();
		const summary = screen.getByRole('alert', { name: 'Check the fields with a message.' });
		await expect
			.element(summary.getByRole('link', { name: 'The passwords do not match' }))
			.toBeVisible();
		const id = repeat.element().getAttribute('aria-describedby')!;
		expect(document.getElementById(id)!.getAttribute('aria-live')).toBe('polite');
		await expectNoAxeViolations();
	});

	it('refuses each blank field under itself, with the summary above them (KIT-48, KIT-50)', async () => {
		const onChangePassword = vi.fn();
		const screen = await renderInMain(AccountScreen, { user, onChangePassword });
		const change = screen.getByRole('button', { name: 'Change password' });
		expect(change.element().closest('form')!.noValidate).toBe(true);
		await change.click();
		const current = screen.getByLabelText('Current password');
		await expect.element(current).toHaveAccessibleDescription('Enter your password');
		await expect
			.element(screen.getByLabelText('New password'))
			.toHaveAccessibleDescription('Use at least 16 characters');
		await expect.element(current).toHaveFocus();
		expect(screen.getByRole('alert').getByRole('link').elements()).toHaveLength(2);
		expect(onChangePassword).not.toHaveBeenCalled();
		await expectNoAxeViolations();
	});

	it('says the rule as a hint, and refuses a short new password under its field (KIT-36, KIT-43)', async () => {
		const onChangePassword = vi.fn();
		const screen = await renderInMain(AccountScreen, { user, onChangePassword });
		const next = screen.getByLabelText('New password');
		await expect.element(next).toHaveAccessibleDescription('At least 16 characters');
		await fillPasswords(screen, 'old-pass', 'too-short', 'too-short');
		expect(onChangePassword).not.toHaveBeenCalled();
		// The message says the same rule, so the hint steps aside for it.
		await expect.element(next).toHaveAccessibleDescription('Use at least 16 characters');
		await expect.element(screen.getByText('At least 16 characters')).not.toBeInTheDocument();
		await expect.element(next).toHaveFocus();
		await expectNoAxeViolations();
	});

	it('says at the new password that it is too long: the API would refuse it as it does a wrong current one', async () => {
		const onChangePassword = vi.fn();
		const screen = await renderInMain(AccountScreen, { user, onChangePassword });
		await fillPasswords(screen, 'old-pass', 'a'.repeat(1025), 'a'.repeat(1025));
		expect(onChangePassword).not.toHaveBeenCalled();
		await expect
			.element(screen.getByLabelText('New password'))
			.toHaveAccessibleDescription('Use a shorter password');
		await expect
			.element(screen.getByLabelText('Current password'))
			.not.toHaveAttribute('aria-invalid', 'true');
	});

	it('says at its field that the current password is wrong, and keeps the others', async () => {
		const screen = await renderInMain(AccountScreen, { user, onChangePassword: () => {} });
		await fillPasswords(screen, 'old-pass', 'a-new-password-1', 'a-new-password-1');
		await screen.rerender({ fieldErrors: { current: 'The current password is wrong' } });
		const current = screen.getByLabelText('Current password');
		await expect.element(current).toHaveAccessibleDescription('The current password is wrong');
		await expect.element(current).toHaveFocus();
		await expect.element(screen.getByLabelText('New password')).toHaveValue('a-new-password-1');
	});

	it("shows the server's refusal of a field under it", async () => {
		const screen = await renderInMain(AccountScreen, {
			user,
			fieldErrors: { confirm: 'The passwords do not match' },
			onChangePassword: () => {}
		});
		await expect
			.element(screen.getByLabelText('Repeat the new password'))
			.toHaveAccessibleDescription('The passwords do not match');
		await expect.element(screen.getByLabelText('Repeat the new password')).toHaveFocus();
		await screen.rerender({ fieldErrors: undefined });
		await expect.element(screen.getByRole('alert')).not.toBeInTheDocument();
	});

	it('the account stands left and what is around it right, the sections of the app after them (KIT-06)', async () => {
		const section = (text: string) => createRawSnippet(() => ({ render: () => `<p>${text}</p>` }));
		const screen = await renderInMain(AccountScreen, {
			user,
			onChangePassword: () => {},
			ssoLinkAvailable: true,
			onLinkSso: () => {},
			main: section('Section left'),
			aside: section('Section right')
		});
		const column = (name: string) =>
			[
				...document.querySelectorAll(
					`[data-slot="page-${name}"] h2, [data-slot="page-${name}"] > p`
				)
			].map((el) => el.textContent!.trim());
		expect(column('main')).toEqual(['Roles', 'Change password', 'Section left']);
		expect(column('aside')).toEqual(['Single sign-on', 'Section right']);
		await expect.element(screen.getByText('Section right')).toBeVisible();
	});

	it('says in the page that the password was changed when the page came back with it, without JavaScript (KIT-34)', async () => {
		await render(Toaster);
		const screen = await renderInMain(AccountScreen, {
			user,
			saved: true,
			onChangePassword: () => {}
		});
		await expect
			.element(screen.getByRole('status'))
			.toHaveTextContent('Your password has been changed.');
		await expect.element(page.getByText('Password changed')).not.toBeInTheDocument();
	});

	it('shows the error, the saved and the busy states', async () => {
		await render(Toaster);
		const screen = await renderInMain(AccountScreen, {
			user,
			error: 'The current password is wrong.',
			onChangePassword: () => {}
		});
		await expect
			.element(screen.getByRole('alert'))
			.toHaveTextContent('The current password is wrong.');
		await expectNoAxeViolations();

		// A change made with JavaScript is a toast (KIT-34).
		await screen.rerender({ error: undefined, saved: true });
		await expect.element(page.getByText('Password changed')).toBeVisible();
		await expect.element(page.getByText('Your password has been changed.')).not.toBeInTheDocument();
		await expectNoAxeViolations();

		await screen.rerender({ saved: false, busy: true });
		await expect.element(screen.getByRole('button', { name: /Change password/ })).toBeDisabled();
		await expect.element(screen.getByRole('status')).toHaveTextContent('Saving');
	});

	it('a saved change clears the password fields', async () => {
		const screen = await renderInMain(AccountScreen, { user, onChangePassword: () => {} });
		await fillPasswords(screen, 'old-pass', 'a-new-password-1', 'a-new-password-1');
		await screen.rerender({ saved: true });
		await expect.element(screen.getByLabelText('Current password')).toHaveValue('');
		await expect.element(screen.getByLabelText('New password')).toHaveValue('');
	});
});

describe('AccountScreen single sign-on', () => {
	it('offers linking through onLinkSso and reports its outcome through props', async () => {
		const onLinkSso = vi.fn();
		const screen = await renderInMain(AccountScreen, {
			user,
			onChangePassword: () => {},
			ssoLinkAvailable: true,
			onLinkSso
		});
		await screen.getByRole('button', { name: 'Link single sign-on' }).click();
		expect(onLinkSso).toHaveBeenCalledOnce();
		await expectNoAxeViolations();
		await screen.rerender({ ssoLinkError: 'This account is already linked.' });
		await expect
			.element(screen.getByRole('alert'))
			.toHaveTextContent('This account is already linked.');
		await expect.element(screen.getByRole('button', { name: 'Link single sign-on' })).toBeVisible();
	});

	// KIT-41: linked just now, or on an earlier visit.
	for (const linked of [{ ssoLinked: true }, { ssoAccountLinked: true }]) {
		it(`says once that the account is linked, and offers no link (${Object.keys(linked)[0]})`, async () => {
			const screen = await renderInMain(AccountScreen, {
				user,
				onChangePassword: () => {},
				ssoLinkAvailable: true,
				onLinkSso: () => {},
				...linked
			});
			await expect
				.element(screen.getByText('This account is linked to single sign-on.'))
				.toBeVisible();
			expect(screen.getByText(/linked to single sign-on/).elements()).toHaveLength(1);
			await expect.element(screen.getByText(/^Link this account/)).not.toBeInTheDocument();
			await expect
				.element(screen.getByRole('button', { name: 'Link single sign-on' }))
				.not.toBeInTheDocument();
			await expectNoAxeViolations();
			// A refusal of a second link still shows.
			await screen.rerender({ ssoLinkError: 'Linking failed, try again' });
			await expect
				.element(screen.getByRole('alert'))
				.toHaveTextContent('Linking failed, try again');
		});
	}

	it('hides linking unless offered, and the password card when there is no password', async () => {
		const screen = await renderInMain(AccountScreen, {
			user,
			onChangePassword: () => {},
			passwordChange: false
		});
		await expect
			.element(screen.getByRole('button', { name: 'Link single sign-on' }))
			.not.toBeInTheDocument();
		await expect.element(screen.getByLabelText('Current password')).not.toBeInTheDocument();
		await expectNoAxeViolations();
	});
});

describe('AccountScreen without JavaScript', () => {
	it('Change password posts current, next and confirm to its action', async () => {
		const screen = await renderInMain(AccountScreen, {
			user,
			action: '?/change',
			onChangePassword: () => {}
		});
		await screen.getByLabelText('Current password').fill('old-pass');
		await screen.getByLabelText('New password').fill('a-new-password-1');
		await screen.getByLabelText('Repeat the new password').fill('a-new-password-1');
		const form = screen.getByRole('button', { name: 'Change password' }).element().closest('form')!;
		expect(form.method).toBe('post');
		expect(form.getAttribute('action')).toBe('?/change');
		expect(Object.fromEntries(new FormData(form))).toEqual({
			username: 'test-user',
			current: 'old-pass',
			next: 'a-new-password-1',
			confirm: 'a-new-password-1'
		});
	});

	it('with ssoLinkAction Link single sign-on posts there; with onLinkSso it reports instead', async () => {
		const onLinkSso = vi.fn();
		const screen = await renderInMain(AccountScreen, {
			user,
			onChangePassword: () => {},
			ssoLinkAvailable: true,
			ssoLinkAction: '/auth/link',
			onLinkSso
		});
		const button = screen.getByRole('button', { name: 'Link single sign-on' });
		const form = button.element().closest('form')!;
		expect(form.method).toBe('post');
		expect(form.getAttribute('action')).toBe('/auth/link');
		await button.click();
		expect(onLinkSso).toHaveBeenCalledOnce();
		await expectNoAxeViolations();
	});

	it('the page header has the account hairline, and the controls are 48 px', async () => {
		const screen = await renderInMain(AccountScreen, { user, onChangePassword: () => {} });
		const header = screen.getByRole('heading', { level: 1 }).element().closest('header')!;
		expect(getComputedStyle(header).borderBottomWidth).toBe('1px');
		for (const label of ['Current password', 'New password', 'Repeat the new password']) {
			expect(screen.getByLabelText(label).element().getBoundingClientRect().height).toBe(48);
		}
		const button = screen.getByRole('button', { name: 'Change password' }).element();
		expect(button.getBoundingClientRect().height).toBe(48);
	});
});
