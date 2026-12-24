/* eslint-disable @typescript-eslint/no-explicit-any -- one table for screens with props of their own */
import type { Component } from 'svelte';
import { page, userEvent } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
	AccessTokensScreen,
	AccountScreen,
	LoginScreen,
	SetPasswordForm,
	UsersScreen,
	loadAgain
} from '../src/lib/index.js';
import { kit } from './app/kit.svelte.js';
import { renderInMain } from './render.js';

const PASSWORD = 'a-new-password-1';
const noop = () => {};
const token = {
	id: 't1',
	name: 'Backup',
	scopes: ['report:read'],
	expiresAt: '2027-01-01T00:00:00Z'
};
const user = { id: 'u1', username: 'sam', roles: [], disabled: false, sso: true };
const users = {
	users: [user],
	roles: ['member'],
	onCreate: noop,
	onDisable: noop,
	onEnable: noop,
	onAssign: noop,
	onRevoke: noop,
	onResetPassword: noop,
	onUnlink: noop
};
const tokens = { tokens: [token], scopes: ['report:read'], onDismissCreated: noop };

type Case = {
	name: string;
	screen: Component<any>;
	props: Record<string, unknown>;
	/** What the page passes while it waits. */
	busy?: string;
	/** Fills the form. */
	fill?: () => Promise<unknown>;
	button: string;
};
const click = (name: string) => page.getByRole('button', { name, exact: true }).click();
const fill = (label: string, value: string) =>
	page.getByLabelText(label, { exact: true }).fill(value);

const cases: Case[] = [
	{
		name: 'Add user',
		screen: UsersScreen,
		props: users,
		fill: async () => {
			await click('Add user');
			await fill('Username', 'kim');
			await fill('Password', PASSWORD);
			await fill('Repeat the password', PASSWORD);
		},
		button: 'Add user'
	},
	{
		name: 'Reset password',
		screen: UsersScreen,
		props: users,
		fill: async () => {
			await page.getByText('sam', { exact: true }).click();
			await click('Reset password for sam');
			await fill('New password', PASSWORD);
			await fill('Repeat the new password', PASSWORD);
		},
		button: 'Reset password'
	},
	{
		name: 'Create token',
		screen: AccessTokensScreen,
		props: { ...tokens, onCreate: noop, onRevoke: noop },
		fill: async () => {
			await fill('Name', 'Phone');
			await page.getByRole('checkbox', { name: 'report:read' }).click();
		},
		button: 'Create token'
	},
	{
		name: 'Sign in',
		screen: LoginScreen,
		props: { appName: 'Reports', onSubmit: noop },
		fill: async () => {
			await fill('Username', 'sam');
			await fill('Password', PASSWORD);
		},
		button: 'Sign in'
	},
	{
		name: 'Sign in with single sign-on',
		screen: LoginScreen,
		props: { appName: 'Reports', onSubmit: noop, ssoAvailable: true, onSso: noop },
		button: 'Sign in with single sign-on'
	},
	{
		name: 'Link single sign-on',
		screen: AccountScreen,
		props: { user, onChangePassword: noop, ssoLinkAvailable: true, onLinkSso: noop },
		busy: 'ssoLinkBusy',
		button: 'Link single sign-on'
	},
	{
		name: 'Set password',
		screen: SetPasswordForm,
		props: { action: '?/set', enhance: () => noop },
		fill: async () => {
			await fill('New password', PASSWORD);
			await fill('Repeat the password', PASSWORD);
		},
		button: 'Set password'
	}
];

const frame = () => new Promise((done) => requestAnimationFrame(done));

describe('the focus stays where the person goes on (review of ux/saves 12)', () => {
	beforeEach(() => kit.reset());
	afterEach(() => vi.unstubAllGlobals());

	for (const { name, screen: Screen, props, busy = 'busy', fill, button } of cases)
		it(`${name} keeps it while it waits and after a refusal`, async () => {
			const screen = await renderInMain(Screen, props);
			await fill?.();
			// The one in the sheet, where a link or button of the same name opened it.
			const pressed = page.getByRole('button', { name: button, exact: true }).last();
			await pressed.click();
			const element = document.activeElement;
			expect(element?.textContent).toContain(button);
			await screen.rerender({ [busy]: true });
			await frame();
			await frame();
			expect(document.activeElement).toBe(element);
			// The second press of a double click lands on the button, not on what lies under it.
			await expect.element(pressed).toHaveAttribute('aria-busy', 'true');
			await userEvent.click(element!, { force: true });
			expect(document.activeElement).toBe(element);
			await screen.rerender({ [busy]: false });
			expect(document.activeElement).toBe(element);
		});

	it('a dialog closed while its change is under way gives it back to the button that opened it', async () => {
		const screen = await renderInMain(AccessTokensScreen, {
			...tokens,
			onCreate: noop,
			onRevoke: noop
		});
		await click('Revoke Backup');
		await click('Revoke');
		await screen.rerender({ busy: true });
		await userEvent.keyboard('{Escape}');
		await expect.element(page.getByRole('alertdialog')).not.toBeInTheDocument();
		await expect
			.element(page.getByRole('button', { name: 'Revoke Backup', exact: true }))
			.toHaveFocus();
	});

	it("goes to the page's title when the list came back without what had it, and else stays", async () => {
		vi.stubGlobal('fetch', async () => Response.json({ type: 'data', nodes: [] }));
		const other = { ...token, id: 't2', name: 'Phone' };
		const screen = await renderInMain(AccessTokensScreen, {
			...tokens,
			tokens: [token, other],
			onCreate: noop,
			onRevoke: noop
		});
		const title = page.getByRole('heading', { level: 1, name: 'Access tokens' });
		const load = async (left: (typeof token)[]) => {
			kit.loaded = () => void screen.rerender({ tokens: left });
			loadAgain();
			await vi.waitFor(() => expect(kit.refreshes).toBeGreaterThan(0));
			await vi.waitFor(() =>
				expect(page.getByRole('button', { name: /^Revoke/ }).elements()).toHaveLength(left.length)
			);
			await frame();
			kit.refreshes = 0;
		};
		const phone = page.getByRole('button', { name: 'Revoke Phone', exact: true });
		(phone.element() as HTMLElement).focus();
		await load([other]);
		await expect.element(phone).toHaveFocus();
		await load([]);
		await expect.element(title).toHaveFocus();
		(title.element() as HTMLElement).blur();
		await load([]);
		expect(document.activeElement).toBe(document.body);
	});
});
