import { describe, expect, it, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { Toaster, when } from '../src/lib/index.js';
import AccessTokensScreen from '../src/lib/screens/AccessTokensScreen.svelte';
import { expectNoAxeViolations } from './axe.js';
import { renderInMain } from './render.js';

const tokens = [
	{ id: 't1', name: 'ci', scopes: ['report:read'], expiresAt: '2027-01-31T00:00:00Z' }
];
const scopes = ['report:read', 'report:write'];
const DAY = 24 * 60 * 60;
const readerZone = Intl.DateTimeFormat().resolvedOptions().timeZone;
const token = (name: string) =>
	getComputedStyle(document.documentElement).getPropertyValue(name).trim();

describe('AccessTokensScreen', () => {
	for (const width of [360, 390, 1280]) {
		it(`a token is a row with Revoke in view, in one card, at ${width} px (KIT-02)`, async () => {
			await page.viewport(width, 800);
			try {
				const screen = await renderInMain(AccessTokensScreen, {
					tokens: [
						...tokens,
						{ ...tokens[0], id: 't2', name: 'a-token-with-a-long-name-of-its-own', scopes }
					],
					scopes,
					onCreate: () => {},
					onRevoke: () => {},
					onDismissCreated: () => {}
				});
				const list = screen.getByRole('list', { name: 'Access tokens' });
				expect(list.element().closest('[data-slot="page-main"]')).not.toBeNull();
				const card = list.element().getBoundingClientRect();
				const rows = list.getByRole('listitem').elements();
				expect(rows).toHaveLength(2);
				for (const row of rows) {
					const revoke = row.querySelector('button')!.getBoundingClientRect();
					const text = row.querySelector('[data-slot="row-list-text"]')!.getBoundingClientRect();
					expect(revoke.height).toBe(48);
					expect(revoke.right).toBeLessThanOrEqual(card.right);
					// At the end of the row, beside the text.
					expect(revoke.left).toBeGreaterThanOrEqual(text.right);
					expect(revoke.top).toBeLessThan(text.bottom);
				}
				expect(document.documentElement.scrollWidth).toBe(width);
			} finally {
				await page.viewport(414, 896);
			}
		});
	}

	it('renders the tokens from props and passes axe', async () => {
		const screen = await renderInMain(AccessTokensScreen, {
			tokens: [{ ...tokens[0], scopes }],
			scopes,
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		await expect
			.element(screen.getByRole('heading', { level: 1, name: 'Access tokens' }))
			.toBeVisible();
		const row = screen.getByRole('listitem').filter({ hasText: 'ci' });
		await expect.element(row.getByText('report:read, report:write')).toBeVisible();
		const expires = when(tokens[0].expiresAt, Date.now(), readerZone);
		await expect.element(row.getByText(`Expires ${expires}`)).toBeVisible();
		await expect
			.element(row.getByText(expires, { exact: true }))
			.toHaveAttribute('datetime', '2027-01-31T00:00:00Z');
		await expectNoAxeViolations();
	});

	it('creates a token with a name, scopes and a lifetime in seconds', async () => {
		const onCreate = vi.fn();
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			onCreate,
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		await screen.getByLabelText('Name').fill('deploy');
		await screen.getByRole('checkbox', { name: 'report:write' }).click();
		await screen.getByLabelText('Expires after').selectOptions('90 days');
		await screen.getByRole('button', { name: 'Create token' }).click();
		expect(onCreate).toHaveBeenCalledExactlyOnceWith({
			name: 'deploy',
			scopes: ['report:write'],
			ttl: 90 * DAY
		});
	});

	it('revokes a token after confirming', async () => {
		const onRevoke = vi.fn();
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			onCreate: () => {},
			onRevoke,
			onDismissCreated: () => {}
		});
		await screen.getByRole('button', { name: 'Revoke ci' }).click();
		const dialog = screen.getByRole('alertdialog', { name: 'Revoke ci?' });
		await expectNoAxeViolations();
		expect(onRevoke).not.toHaveBeenCalled();
		await dialog.getByRole('button', { name: 'Revoke' }).click();
		expect(onRevoke).toHaveBeenCalledExactlyOnceWith('t1');
		await expect.element(dialog).toBeVisible();
	});

	it('shows a created token once, offers a copy, and stores it nowhere', async () => {
		const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue();
		const cookiesBefore = document.cookie;
		localStorage.clear();
		sessionStorage.clear();
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			created: { name: 'deploy', token: 'tok-secret-value' },
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		await expect.element(screen.getByLabelText('New token')).toHaveValue('tok-secret-value');
		await expect.element(screen.getByText(/not shown again/)).toBeVisible();
		await expectNoAxeViolations();
		const fill = (name: string) =>
			getComputedStyle(screen.getByRole('button', { name }).element()).backgroundColor;
		// Copy is the filled button until it was used, then Done is (KIT-39).
		const [filled, plain] = [fill('Copy the token'), fill('Done')];
		expect(filled).toBe(token('--primary'));
		expect(plain).not.toBe(filled);
		await screen.getByRole('button', { name: 'Copy the token' }).click();
		expect(writeText).toHaveBeenCalledExactlyOnceWith('tok-secret-value');
		await expect.poll(() => fill('Done')).toBe(filled);
		expect(fill('Copy the token')).not.toBe(filled);
		await expect.element(screen.getByText('Copied')).toBeVisible();
		expect(localStorage.length).toBe(0);
		expect(sessionStorage.length).toBe(0);
		expect(document.cookie).toBe(cookiesBefore);

		await screen.rerender({ created: undefined });
		await expect.element(screen.getByLabelText('New token')).not.toBeInTheDocument();
		expect(document.body.innerHTML).not.toContain('tok-secret-value');
	});

	it('a failed copy says so and selects the token for a manual copy', async () => {
		vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'));
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			created: { name: 'deploy', token: 'tok-secret-value' },
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		await screen.getByRole('button', { name: 'Copy the token' }).click();
		await expect
			.element(screen.getByText('Could not copy. The token is selected; copy it by hand.'))
			.toBeVisible();
		const input = screen.getByLabelText('New token').element() as HTMLInputElement;
		await expect.element(input).toHaveFocus();
		expect(
			getComputedStyle(screen.getByRole('button', { name: 'Done' }).element()).backgroundColor
		).toBe(token('--primary'));
		expect(input.value.slice(input.selectionStart!, input.selectionEnd!)).toBe('tok-secret-value');
	});

	it('shows the error and the busy state', async () => {
		const onCreate = vi.fn();
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			createError: 'The token could not be created.',
			onCreate,
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		await expect
			.element(screen.getByRole('alert'))
			.toHaveTextContent('The token could not be created.');
		await expectNoAxeViolations();

		await screen.rerender({ createError: undefined, busy: true });
		await expect.element(screen.getByRole('button', { name: /Create token/ })).toBeDisabled();
		await expect.element(screen.getByRole('button', { name: 'Revoke ci' })).toBeDisabled();
		await expect.element(screen.getByRole('status')).toHaveTextContent('Working');
		await expectNoAxeViolations();
	});

	it('shows each error with its own action only', async () => {
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			createError: 'Create failed.',
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		const form = screen.getByRole('button', { name: 'Create token' }).element().closest('form')!;
		await expect.element(screen.getByRole('alert')).toHaveTextContent('Create failed.');
		expect(screen.getByRole('alert').element().compareDocumentPosition(form)).toBe(
			Node.DOCUMENT_POSITION_FOLLOWING
		);
		await screen.getByRole('button', { name: 'Revoke ci' }).click();
		const dialog = screen.getByRole('alertdialog', { name: 'Revoke ci?' });
		expect(dialog.getByRole('alert').elements()).toHaveLength(0);
		await screen.rerender({ createError: undefined, revokeError: 'Revoke failed.' });
		await expect.element(dialog.getByRole('alert')).toHaveTextContent('Revoke failed.');
		await expectNoAxeViolations();
	});

	it('a failed create keeps the name and scopes; a created token clears the form', async () => {
		const onCreate = vi.fn();
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			onCreate,
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		await screen.getByLabelText('Name').fill('deploy');
		await screen.getByRole('checkbox', { name: 'report:write' }).click();
		await screen.getByRole('button', { name: 'Create token' }).click();
		expect(onCreate).toHaveBeenCalledOnce();

		await screen.rerender({ createError: 'The token could not be created.' });
		await expect.element(screen.getByLabelText('Name')).toHaveValue('deploy');
		await expect.element(screen.getByRole('checkbox', { name: 'report:write' })).toBeChecked();

		await screen.rerender({ createError: undefined, created: { name: 'deploy', token: 'tok-1' } });
		await expect.element(screen.getByLabelText('Name')).toHaveValue('');
		await expect.element(screen.getByRole('checkbox', { name: 'report:write' })).not.toBeChecked();
	});

	it('a failed revoke keeps the dialog open with the error; success closes it with a toast (KIT-34)', async () => {
		await render(Toaster);
		const onRevoke = vi.fn();
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			onCreate: () => {},
			onRevoke,
			onDismissCreated: () => {}
		});
		await screen.getByRole('button', { name: 'Revoke ci' }).click();
		const dialog = screen.getByRole('alertdialog', { name: 'Revoke ci?' });
		const confirm = dialog.getByRole('button', { name: 'Revoke' });
		await confirm.click();
		// While it is revoked the button keeps the focus, and takes no second press.
		await screen.rerender({ busy: true });
		await new Promise((resolve) => setTimeout(resolve, 50));
		await expect.element(confirm).toHaveFocus();
		await userEvent.keyboard('{Enter}');
		expect(onRevoke).toHaveBeenCalledOnce();
		await screen.rerender({ busy: false, revokeError: 'The token could not be revoked.' });
		await expect.element(dialog).toBeVisible();
		await expect
			.element(dialog.getByRole('alert'))
			.toHaveTextContent('The token could not be revoked.');
		await expectNoAxeViolations();
		await screen.rerender({ revokeError: undefined, revoked: true });
		await expect.element(dialog).not.toBeInTheDocument();
		await expect.element(page.getByText('ci revoked')).toBeVisible();
	});

	it('says in the page which token was revoked without JavaScript (KIT-34)', async () => {
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			revokedName: 'deploy',
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		await expect.element(screen.getByRole('status')).toHaveTextContent('deploy revoked');
		await expectNoAxeViolations();
	});

	it('the created token stays until the user says Done', async () => {
		const onDismissCreated = vi.fn();
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			created: { name: 'deploy', token: 'tok-1' },
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated
		});
		await screen.getByRole('button', { name: 'Done' }).click();
		expect(onDismissCreated).toHaveBeenCalledOnce();
		await expect.element(screen.getByLabelText('New token')).toHaveValue('tok-1');
	});
});

describe('AccessTokensScreen with its Create token page', () => {
	it('Create token is a link that opens its page in a sheet, and the screen has no form of its own', async () => {
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			newTokenHref: '/account/tokens/new',
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		const link = screen.getByRole('link', { name: 'Create token' });
		await expect.element(link).toHaveAttribute('href', '/account/tokens/new');
		await expect.element(link).toHaveAttribute('data-drawer', 'Create token');
		expect(link.element().getBoundingClientRect().height).toBe(48);
		expect(screen.getByRole('button', { name: 'Create token' }).elements()).toHaveLength(0);
		expect(screen.getByRole('group', { name: 'Scopes' }).elements()).toHaveLength(0);
		await expectNoAxeViolations();
	});

	it('with no token, an empty state says what one is and holds the one Create token (KIT-18)', async () => {
		const screen = await renderInMain(AccessTokensScreen, {
			tokens: [],
			scopes,
			newTokenHref: '/account/tokens/new',
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		await expect.element(screen.getByText('No access tokens yet')).toBeVisible();
		await expect
			.element(
				screen.getByText(
					'A token lets a script or another app sign in as you, with only the access you choose.'
				)
			)
			.toBeVisible();
		const link = screen.getByRole('link', { name: 'Create token' });
		expect(link.elements()).toHaveLength(1);
		expect(link.element().closest('[data-slot="empty-state"]')).not.toBeNull();
		await expect.element(link).toHaveAttribute('href', '/account/tokens/new');
		await expect.element(screen.getByRole('table')).not.toBeInTheDocument();
		await expectNoAxeViolations();
	});

	it('without a scope to give there is no Create token, and the empty state says why (KIT-08)', async () => {
		const screen = await renderInMain(AccessTokensScreen, {
			tokens: [],
			scopes: [],
			canCreate: false,
			newTokenHref: '/account/tokens/new',
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		await expect.element(screen.getByText('No access tokens', { exact: true })).toBeVisible();
		await expect
			.element(
				screen.getByText(
					'Your roles give no access that a token could carry. Ask an administrator for a role.'
				)
			)
			.toBeVisible();
		const none = async () => {
			for (const role of ['link', 'button'] as const) {
				await expect
					.element(screen.getByRole(role, { name: 'Create token' }))
					.not.toBeInTheDocument();
			}
		};
		await none();
		await expectNoAxeViolations();
		// The tokens of an earlier role can still be revoked; and without its page the screen has no form either.
		await screen.rerender({ tokens, newTokenHref: undefined });
		await none();
		await expect.element(screen.getByRole('button', { name: 'Revoke ci' })).toBeVisible();
	});
});

describe('AccessTokensScreen revoke', () => {
	it('Revoke is an alert dialog, the consequence first; Cancel closes it and returns focus', async () => {
		const onRevoke = vi.fn();
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			onCreate: () => {},
			onRevoke,
			onDismissCreated: () => {}
		});
		const revoke = screen.getByRole('button', { name: 'Revoke ci' });
		await revoke.click();
		const dialog = screen.getByRole('alertdialog', { name: 'Revoke ci?' });
		await expect
			.element(dialog)
			.toHaveAccessibleDescription('Anything using this token loses access at once.');
		for (const name of ['Cancel', 'Revoke']) {
			const box = dialog
				.getByRole('button', { name, exact: true })
				.element()
				.getBoundingClientRect();
			expect(box.height).toBe(48);
		}
		await dialog.getByRole('button', { name: 'Cancel' }).click();
		await expect.element(dialog).not.toBeInTheDocument();
		await expect.element(revoke).toHaveFocus();
		expect(onRevoke).not.toHaveBeenCalled();

		await revoke.click();
		await userEvent.keyboard('{Escape}');
		await expect.element(dialog).not.toBeInTheDocument();
		await expect.element(revoke).toHaveFocus();
	});

	it('without JavaScript Revoke posts the token, and confirmRevoke asks on the page', async () => {
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		const row = screen.getByRole('button', { name: 'Revoke ci' }).element().closest('form')!;
		expect(row.method).toBe('post');
		expect(row.getAttribute('action')).toBe('?/revoke');
		expect(Object.fromEntries(new FormData(row))).toEqual({ id: 't1', name: 'ci' });

		await screen.rerender({
			confirmRevoke: { id: 't1', name: 'ci' },
			revokeError: 'Revoke failed.'
		});
		const ask = screen.getByRole('group', { name: 'Revoke ci?' });
		await expect
			.element(ask)
			.toMatchTextContent(/Anything using this token loses access at once\./);
		await expect.element(ask.getByRole('alert')).toHaveTextContent('Revoke failed.');
		const confirm = ask
			.getByRole('button', { name: 'Revoke', exact: true })
			.element()
			.closest('form')!;
		expect(confirm.getAttribute('action')).toBe('?/revoke');
		expect(Object.fromEntries(new FormData(confirm))).toEqual({
			id: 't1',
			name: 'ci',
			confirmed: 'yes'
		});
		await expect.element(ask.getByRole('link', { name: 'Cancel' })).toHaveAttribute('href', '?');
		await expectNoAxeViolations();
	});

	it("the screen's own form posts name, scopes and lifetime without JavaScript", async () => {
		const screen = await renderInMain(AccessTokensScreen, {
			tokens,
			scopes,
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		await screen.getByLabelText('Name').fill('deploy');
		await screen.getByRole('checkbox', { name: 'report:write' }).click();
		const form = screen.getByRole('button', { name: 'Create token' }).element().closest('form')!;
		expect(form.method).toBe('post');
		expect(form.getAttribute('action')).toBe('?/create');
		expect([...new FormData(form).entries()]).toEqual([
			['name', 'deploy'],
			['scopes', 'report:write'],
			['ttl', String(30 * DAY)]
		]);
	});
});
