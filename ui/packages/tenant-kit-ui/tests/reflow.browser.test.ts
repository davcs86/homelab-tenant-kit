import type { Component } from 'svelte';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import {
	AccessTokensScreen,
	AccountScreen,
	EmptyState,
	ErrorScreen,
	LoginScreen,
	PageHeader,
	SetPasswordForm,
	SyncSheet,
	UndoAlert,
	UsersScreen
} from '../src/lib/index.js';
import FailureAlert from '../src/lib/patterns/FailureAlert.svelte';
import type { Entry, Outbox, OutboxStatus, Store } from '../src/lib/offline/index.js';
import { renderInMain, settled } from './render.js';

// The states of the kit's screens that the generated end-to-end sweep does not reach, at the narrowest window that
// the design system keeps from scrolling sideways, with names as long as they come.
const LONG = 'quarterly-report-with-corrections-and-attachments-of-every-year-1';
const long = (start: string) => (start + LONG).slice(0, 64);
const failure = {
	title: "Couldn't save.",
	sentence: 'You were signed out. Sign in on another tab, then save again.',
	offer: 'sign-in' as const
};
const token = {
	id: 't',
	name: long('t-'),
	scopes: [long('a.')],
	expiresAt: '2027-01-02T03:04:05Z'
};
const user = { id: 'u', username: long('u-'), roles: [long('r-')], disabled: true, sso: true };

const tokens = {
	tokens: [token],
	scopes: [long('a.'), long('b.')],
	onCreate: vi.fn(),
	onRevoke: vi.fn(),
	onDismissCreated: vi.fn()
};
const users = {
	users: [user],
	roles: [long('r-')],
	onCreate: vi.fn(),
	onDisable: vi.fn(),
	onEnable: vi.fn(),
	onAssign: vi.fn(),
	onRevoke: vi.fn(),
	onResetPassword: vi.fn(),
	onUnlink: vi.fn()
};
const account = {
	user: { username: user.username, roles: user.roles },
	onChangePassword: vi.fn(),
	onLinkSso: vi.fn(),
	ssoLinkAvailable: true
};

function sync() {
	const status: OutboxStatus = {
		state: 'blocked',
		waiting: 1,
		refused: 1,
		stuck: 1,
		persisted: false,
		reloadNeeded: false
	};
	const entry = (id: string, state: Entry['state']): Entry => ({
		id,
		userId: 'u',
		method: `acme.v1.Rides/${long('Add')}`,
		body: {},
		createdAt: new Date().toISOString(),
		state,
		attempts: 0,
		serverErrors: 0,
		...(state === 'refused' && { refusal: { name: long('m-') } })
	});
	return {
		open: true,
		names: {},
		updateReady: true,
		onUpdate: vi.fn(),
		store: {
			entries: async () => [entry('1', 'refused'), entry('2', 'stuck'), entry('3', 'waiting')]
		} as unknown as Store,
		outbox: {
			status: {
				subscribe: (listener: (s: OutboxStatus) => void) => (listener(status), () => {})
			}
		} as unknown as Outbox
	};
}

const states: [string, unknown, object][] = [
	['Access tokens, none yet', AccessTokensScreen, { ...tokens, tokens: [], newTokenHref: '/n' }],
	['Access tokens, none possible', AccessTokensScreen, { ...tokens, tokens: [], canCreate: false }],
	[
		'Access tokens, one just created',
		AccessTokensScreen,
		{ ...tokens, newTokenHref: '/n', created: { name: token.name, token: 'x'.repeat(43) } }
	],
	[
		'Access tokens with its own form, a refusal and the confirmation without JavaScript',
		AccessTokensScreen,
		{ ...tokens, createError: long('e-'), confirmRevoke: token, revokeError: failure, busy: true }
	],
	['Access tokens, one revoked', AccessTokensScreen, { ...tokens, revokedName: token.name }],
	['Users, none yet', UsersScreen, { ...users, users: [] }],
	[
		'Users, a refusal in its row',
		UsersScreen,
		{ ...users, refusedId: 'u', disableError: failure, lockedOut: true, busy: true }
	],
	[
		'Users, what was done without JavaScript',
		UsersScreen,
		{
			...users,
			toggled: { id: 'u', disabled: true },
			unlinkedUsername: user.username,
			savedMessage: `Password reset for ${user.username}`,
			confirmUnlink: user,
			unlinkError: long('e-')
		}
	],
	['Users from a directory', UsersScreen, { ...users, localAccounts: false, directoryNote: LONG }],
	['Account, refused', AccountScreen, { ...account, error: failure, fieldErrors: { next: LONG } }],
	['Account, linking failed', AccountScreen, { ...account, ssoLinkError: LONG, ssoLinkBusy: true }],
	[
		'Sign in, refused',
		LoginScreen,
		{ appName: LONG, error: LONG, ssoAvailable: true, onSubmit: vi.fn(), onSso: vi.fn() }
	],
	['No such page', ErrorScreen, { appName: 'Reports', status: 404 }],
	['A failed page', ErrorScreen, { appName: 'Reports', status: 500, message: LONG }],
	['A new password', SetPasswordForm, { action: '?/x', error: LONG, cancel: '/users' }],
	['A failed save', FailureAlert, { failure }],
	['Undo', UndoAlert, { message: LONG, action: '?/undo', data: {}, label: 'Undo' }],
	['An empty list', EmptyState, { title: LONG, description: LONG }],
	['A page header', PageHeader, { title: LONG, back: { href: '/', label: LONG } }],
	['Sync', SyncSheet, sync()]
];

beforeEach(async () => {
	await page.viewport(320, 640);
});

afterEach(async () => {
	document.documentElement.style.fontSize = '';
	await page.viewport(414, 896);
});

/** What passes the right edge of the page's or the sheet's padding. */
function past(root: Element): string[] {
	const right =
		root.getBoundingClientRect().right - parseFloat(getComputedStyle(root).paddingRight);
	return [...root.querySelectorAll('*')]
		.filter((el) => !el.closest('.sr-only, svg, [data-slot=sheet-close]') && el.checkVisibility())
		.filter((el) => el.getBoundingClientRect().right > right + 0.5)
		.map((el) => `${el.tagName} "${el.textContent?.trim().slice(0, 40)}"`);
}

it.each(states)(
	'%s: nothing passes a window of 320 px, also with its text at twice the size',
	async (_, screen, props) => {
		const result = await renderInMain(screen as Component, props);
		const main = result.baseElement.querySelector<HTMLElement>('main')!;
		main.style.padding = '0 1rem';
		const sheet = 'open' in props ? page.getByRole('dialog').element() : null;
		if (sheet) {
			await expect.element(page.getByRole('list')).toBeVisible();
			await settled(sheet);
		}
		const root = sheet ?? document.documentElement;
		for (const size of ['', '200%']) {
			document.documentElement.style.fontSize = size;
			expect(past(sheet ?? main), size).toEqual([]);
			expect(root.scrollWidth, size).toBe(root.clientWidth);
		}
	}
);
