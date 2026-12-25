import { describe, expect, it, vi } from 'vitest';
import { userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import LoginScreen from '../src/lib/screens/LoginScreen.svelte';
import { SENTENCES } from '../src/lib/sentences.js';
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
			.element(screen.getByRole('button', { name: 'Sign in with single sign-on' }))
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
			error: 'Incorrect username or password',
			onSubmit: () => {}
		});
		await expect
			.element(screen.getByRole('alert'))
			.toHaveTextContent('Incorrect username or password');
		await expectNoAxeViolations();
	});

	it("the kit's sentences about the first field say its label, whoever sends them; the app's own stay", async () => {
		const own = 'This email may not sign in here';
		const show = (props: object) => ({ appName: 'Reports', onSubmit: () => {}, ...props });
		const screen = await render(LoginScreen, show({ usernameLabel: 'Email' }));
		for (const [error, said] of [
			[SENTENCES.wrongCredentials, 'Incorrect email or password'],
			[own, own]
		]) {
			await screen.rerender({ error });
			await expect.element(screen.getByRole('alert')).toHaveTextContent(said);
		}
		// Without JavaScript the server's action refuses the blank field, in the kit's sentence.
		await screen.rerender({ error: undefined, fieldErrors: { username: 'Enter your username' } });
		const email = screen.getByLabelText('Email');
		await expect.element(email).toHaveAccessibleDescription('Enter your email');
		await screen.rerender({ usernameLabel: 'Employee ID' });
		await expect
			.element(screen.getByLabelText('Employee ID'))
			.toHaveAccessibleDescription('Enter your employee ID');
		await screen.rerender({ usernameLabel: undefined, error: SENTENCES.wrongCredentials });
		await expect.element(screen.getByRole('alert')).toHaveTextContent(SENTENCES.wrongCredentials);
	});

	it('refuses each blank field under itself, not in a bubble of the browser (KIT-48)', async () => {
		const onSubmit = vi.fn();
		const screen = await render(LoginScreen, { appName: 'Reports', onSubmit });
		const username = screen.getByLabelText('Username');
		const password = screen.getByLabelText('Password');
		const signIn = screen.getByRole('button', { name: 'Sign in', exact: true });
		expect(signIn.element().closest('form')!.noValidate).toBe(true);
		await signIn.click();
		await expect.element(username).toHaveAccessibleDescription('Enter your username');
		await expect.element(password).toHaveAccessibleDescription('Enter your password');
		await expect.element(username).toHaveAttribute('aria-invalid', 'true');
		await expect.element(username).toHaveFocus();
		await expectNoAxeViolations();
		await username.fill('test-user');
		await signIn.click();
		await expect.element(username).not.toHaveAttribute('aria-invalid');
		await expect.element(password).toHaveFocus();
		expect(onSubmit).not.toHaveBeenCalled();
		await password.fill('test-pass');
		await signIn.click();
		expect(onSubmit).toHaveBeenCalledOnce();
		await expect.element(password).not.toHaveAttribute('aria-invalid');
	});

	it("shows the server's refusal of a field under it, until the next answer", async () => {
		const screen = await render(LoginScreen, {
			appName: 'Reports',
			username: 'test-user',
			fieldErrors: { password: 'Enter your password' },
			onSubmit: () => {}
		});
		const password = screen.getByLabelText('Password');
		await expect.element(password).toHaveAccessibleDescription('Enter your password');
		await password.fill('test-pass');
		await screen.getByRole('button', { name: 'Sign in', exact: true }).click();
		await expect.element(password).not.toHaveAttribute('aria-invalid');
		await screen.rerender({ fieldErrors: { password: 'Enter your password' } });
		await expect.element(password).toHaveAttribute('aria-invalid', 'true');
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

	it('shows one message after a second try: the last answer goes when the form was not sent', async () => {
		const error = 'Incorrect username or password';
		const onSubmit = vi.fn();
		const screen = await render(LoginScreen, { appName: 'Reports', username: 'sam', onSubmit });
		await screen.rerender({ error });
		await expect.element(screen.getByRole('alert')).toHaveTextContent(error);
		await screen.getByRole('button', { name: 'Sign in', exact: true }).click();
		await expect.element(screen.getByText('Enter your password')).toBeVisible();
		await expect.element(screen.getByText(error)).not.toBeInTheDocument();
		await screen.getByLabelText('Password').fill('test-pass');
		await screen.getByRole('button', { name: 'Sign in', exact: true }).click();
		expect(onSubmit).toHaveBeenCalledOnce();
		await screen.rerender({ error: undefined });
		await screen.rerender({ error });
		await expect.element(screen.getByText(error)).toBeVisible();
	});

	it('offers single sign-on when available and reports it through onSso', async () => {
		const onSso = vi.fn();
		const screen = await render(LoginScreen, {
			appName: 'Reports',
			ssoAvailable: true,
			onSubmit: () => {},
			onSso
		});
		await screen.getByRole('button', { name: 'Sign in with single sign-on' }).click();
		expect(onSso).toHaveBeenCalledOnce();
		await expectNoAxeViolations();
	});
});

describe('LoginScreen without passwords', () => {
	it('shows only the single sign-on button', async () => {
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
		await screen.getByRole('button', { name: 'Sign in with single sign-on' }).click();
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
		await screen.rerender({ error: 'Incorrect username or password' });
		await expect.element(screen.getByLabelText('Password')).toHaveValue('');
		await expect.element(screen.getByLabelText('Username')).toHaveValue('test-user');
		await expectNoAxeViolations();
	});

	it('keeps the password when it was not the problem (KIT-49)', async () => {
		const screen = await render(LoginScreen, {
			appName: 'Reports',
			username: 'test-user',
			onSubmit: () => {}
		});
		const password = screen.getByLabelText('Password');
		await password.fill('test-pass');
		await screen.rerender({ error: 'Too many attempts', keepPassword: true });
		await expect.element(screen.getByRole('alert')).toHaveTextContent('Too many attempts');
		await expect.element(password).toHaveValue('test-pass');
		// The next answer says that it is wrong.
		await screen.rerender({ error: undefined });
		await screen.rerender({ error: 'Incorrect username or password', keepPassword: false });
		await expect.element(password).toHaveValue('');
	});

	it('with ssoAction the single sign-on button posts there; with onSso it reports instead', async () => {
		const onSso = vi.fn();
		const screen = await render(LoginScreen, {
			appName: 'Reports',
			ssoAvailable: true,
			ssoAction: '/auth/login',
			onSubmit: () => {},
			onSso
		});
		const button = screen.getByRole('button', { name: 'Sign in with single sign-on' });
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
		for (const name of ['Sign in', 'Sign in with single sign-on']) {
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
