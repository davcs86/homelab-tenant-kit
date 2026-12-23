import { type Page } from '@playwright/test';
import { admin, dialog, expect, hydrated, serverDatesAtFixedNow, signIn, test } from './reference';

// /account/tokens: the list with one token, the Create token sheet, a token just created (its value masked)
// and the Revoke confirmation. Every token of ref-admin's is revoked first and last, so each run starts empty.
const KEPT = 'ci-deploy';
const MADE = 'reports-export';

const token = (page: Page, name: string) =>
	page.getByRole('list', { name: 'Access tokens' }).getByText(name, { exact: true });

async function revokeAll(page: Page) {
	await hydrated(page, '/account/tokens');
	const revoke = page.getByRole('button', { name: /^Revoke / });
	while ((await revoke.count()) > 0) {
		const name = (await revoke.first().getAttribute('aria-label'))!.slice('Revoke '.length);
		const confirm = await dialog(page, () => revoke.first(), `Revoke ${name}?`, 'alertdialog');
		await confirm.getByRole('button', { name: 'Revoke', exact: true }).click();
		await expect(token(page, name)).toHaveCount(0);
	}
}

async function create(page: Page, name: string): Promise<void> {
	const sheet = await dialog(
		page,
		() => page.getByRole('link', { name: 'Create token', exact: true }),
		'Create token'
	);
	await sheet.getByLabel('Name').fill(name);
	await sheet.getByRole('group', { name: 'Scopes' }).getByRole('checkbox').first().check();
	await sheet.getByRole('button', { name: 'Create token' }).click();
	await expect(sheet.getByLabel('New token')).toHaveValue(/^[A-Za-z0-9_-]{43}$/);
}

test('tokens', async ({ page, capture }) => {
	await signIn(page, admin);
	await revokeAll(page);
	try {
		await create(page, KEPT);
		await page
			.getByRole('dialog', { name: 'Create token' })
			.getByRole('button', { name: 'Done' })
			.click();
		await hydrated(page, '/account/tokens');
		await expect(token(page, KEPT)).toBeVisible();
		await serverDatesAtFixedNow(page);
		await capture('01-list');

		await dialog(
			page,
			() => page.getByRole('link', { name: 'Create token', exact: true }),
			'Create token'
		);
		await serverDatesAtFixedNow(page);
		await capture('02-new-token-sheet');

		await page.keyboard.press('Escape');
		await hydrated(page, '/account/tokens');
		await create(page, MADE);
		const sheet = page.getByRole('dialog', { name: 'Create token' });
		// The sheet shows the token before the list behind it refreshes: wait for the new row, or the dates below are
		// fixed before it renders and it shows the real expiry (kit main fdb0af0, desktop-dark: Jan 12, 2027).
		await expect(token(page, MADE)).toBeVisible();
		await serverDatesAtFixedNow(page);
		await capture('03-created', { mask: [sheet.getByLabel('New token')] });

		await hydrated(page, '/account/tokens');
		await dialog(
			page,
			() => page.getByRole('button', { name: `Revoke ${KEPT}`, exact: true }),
			`Revoke ${KEPT}?`,
			'alertdialog'
		);
		await serverDatesAtFixedNow(page);
		await capture('04-revoke-confirm');
	} finally {
		await revokeAll(page);
	}
});
