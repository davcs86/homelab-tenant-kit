import { describe, expect, it, vi } from 'vitest';
import { userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import LoginScreen from '../src/lib/screens/LoginScreen.svelte';
import { expectNoAxeViolations } from './axe.js';

describe('LoginScreen', () => {
	it('renders from props and passes axe', async () => {
		const screen = await render(LoginScreen, { appName: 'Reports', onSubmit: () => {} });
		await expect.element(screen.getByRole('heading', { level: 1, name: 'Reports' })).toBeVisible();
		await expect
			.element(screen.getByLabelText('Username'))
			.toHaveAttribute('autocomplete', 'username');
		await expect
			.element(screen.getByLabelText('Password'))
			.toHaveAttribute('autocomplete', 'current-password');
		await expect
			.element(screen.getByRole('button', { name: 'Sign in with SSO' }))
			.not.toBeInTheDocument();
		await expectNoAxeViolations();
	});

	it('submits the credentials through onSubmit, from the keyboard', async () => {
		const onSubmit = vi.fn();
		const screen = await render(LoginScreen, { appName: 'Reports', onSubmit });
		await screen.getByLabelText('Username').fill('test-user');
		await screen.getByLabelText('Password').fill('test-pass');
		await userEvent.keyboard('{Enter}');
		expect(onSubmit).toHaveBeenCalledExactlyOnceWith({
			username: 'test-user',
			password: 'test-pass'
		});
	});
});

describe('LoginScreen states', () => {
	it('shows the error as an alert', async () => {
		const screen = await render(LoginScreen, {
			appName: 'Reports',
			error: 'Wrong username or password.',
			onSubmit: () => {}
		});
		await expect
			.element(screen.getByRole('alert'))
			.toHaveTextContent('Wrong username or password.');
		await expectNoAxeViolations();
	});

	it('while busy, the button is disabled and nothing is submitted', async () => {
		const onSubmit = vi.fn();
		const screen = await render(LoginScreen, { appName: 'Reports', busy: true, onSubmit });
		await expect.element(screen.getByRole('button', { name: /Sign in/ })).toBeDisabled();
		await expect.element(screen.getByRole('status')).toHaveTextContent('Signing in');
		await screen.getByLabelText('Username').fill('test-user');
		await screen.getByLabelText('Password').fill('test-pass');
		await userEvent.keyboard('{Enter}');
		expect(onSubmit).not.toHaveBeenCalled();
		await expectNoAxeViolations();
	});

	it('offers SSO when available and reports it through onSso', async () => {
		const onSso = vi.fn();
		const screen = await render(LoginScreen, {
			appName: 'Reports',
			ssoAvailable: true,
			onSubmit: () => {},
			onSso
		});
		await screen.getByRole('button', { name: 'Sign in with SSO' }).click();
		expect(onSso).toHaveBeenCalledOnce();
		await expectNoAxeViolations();
	});
});

describe('LoginScreen without passwords', () => {
	it('shows only the SSO button', async () => {
		const onSso = vi.fn();
		const screen = await render(LoginScreen, {
			appName: 'Reports',
			ssoAvailable: true,
			passwordAvailable: false,
			onSubmit: () => {},
			onSso
		});
		await expect.element(screen.getByLabelText('Password')).not.toBeInTheDocument();
		await expect
			.element(screen.getByRole('button', { name: 'Sign in', exact: true }))
			.not.toBeInTheDocument();
		await screen.getByRole('button', { name: 'Sign in with SSO' }).click();
		expect(onSso).toHaveBeenCalledOnce();
		await expectNoAxeViolations();
	});
});

describe('LoginScreen without JavaScript', () => {
	it('the password form posts username and password to its action', async () => {
		const screen = await render(LoginScreen, {
			appName: 'Reports',
			action: '/login',
			onSubmit: () => {}
		});
		const form = screen
			.getByRole('button', { name: 'Sign in', exact: true })
			.element()
			.closest('form')!;
		expect(form.method).toBe('post');
		expect(form.getAttribute('action')).toBe('/login');
		expect([...new FormData(form).keys()]).toEqual(['username', 'password']);
	});

	it('a refusal keeps the username it was given and clears the password', async () => {
		const screen = await render(LoginScreen, {
			appName: 'Reports',
			username: 'test-user',
			onSubmit: () => {}
		});
		await expect.element(screen.getByLabelText('Username')).toHaveValue('test-user');
		await screen.getByLabelText('Password').fill('test-pass');
		await screen.rerender({ error: 'The username or password is not right' });
		await expect.element(screen.getByLabelText('Password')).toHaveValue('');
		await expect.element(screen.getByLabelText('Username')).toHaveValue('test-user');
		await expectNoAxeViolations();
	});

	it('with ssoAction the SSO button posts there; with onSso it reports instead', async () => {
		const onSso = vi.fn();
		const screen = await render(LoginScreen, {
			appName: 'Reports',
			ssoAvailable: true,
			ssoAction: '/auth/login',
			onSubmit: () => {},
			onSso
		});
		const button = screen.getByRole('button', { name: 'Sign in with SSO' });
		const form = button.element().closest('form')!;
		expect(form.method).toBe('post');
		expect(form.getAttribute('action')).toBe('/auth/login');
		await expect.element(button).toHaveAttribute('type', 'submit');
		await button.click();
		expect(onSso).toHaveBeenCalledOnce();
		await expectNoAxeViolations();
	});
});

describe('LoginScreen on the design system', () => {
	it('a standalone page, 24 px down and 20 px in, with a centred card and a 52 px primary', async () => {
		const screen = await render(LoginScreen, {
			appName: 'Reports',
			ssoAvailable: true,
			onSubmit: () => {},
			onSso: () => {}
		});
		const main = screen.getByRole('main').element();
		expect(getComputedStyle(main).paddingTop).toBe('24px');
		expect(getComputedStyle(main).paddingLeft).toBe('20px');
		expect(getComputedStyle(main).justifyContent).toBe('center');
		for (const name of ['Sign in', 'Sign in with SSO']) {
			const box = screen
				.getByRole('button', { name, exact: true })
				.element()
				.getBoundingClientRect();
			expect(box.height).toBe(52);
		}
		for (const label of ['Username', 'Password']) {
			expect(screen.getByLabelText(label).element().getBoundingClientRect().height).toBe(48);
		}
	});
});
