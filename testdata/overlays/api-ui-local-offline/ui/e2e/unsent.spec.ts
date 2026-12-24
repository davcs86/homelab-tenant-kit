import { expect, test } from '@playwright/test';
import { person, signIn } from './env';

// collections.ts's unsent (kit v1.8.0): what the app keeps on this device alone is no "Synced", and not lost with a
// sign-out that does not ask.

test('what only the app holds is not "Synced": the status counts it, the sheet leads to it, signing out asks', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	const status = (word: string) => page.getByRole('status').getByRole('link', { name: word, exact: true });
	await expect(status('Synced')).toBeVisible();
	await page.getByRole('button', { name: 'Keep a draft' }).click();
	await expect(status('1 not sent')).toBeVisible();

	// On another page, drawn by the server, too.
	await page.goto('/account');
	await status('1 not sent').click();
	const sheet = page.getByRole('dialog', { name: 'Sync' });
	await expect(sheet.getByText('1 draft is on this device only.')).toBeVisible();
	await expect(sheet.getByText('Nothing is waiting to be sent.')).toHaveCount(0);
	await sheet.getByRole('button', { name: 'Done' }).click();
	await expect(sheet).toBeHidden();

	await page.getByRole('navigation', { name: 'Primary' }).getByRole('button', { name: 'Sign out' }).click();
	const ask = page.getByRole('alertdialog', { name: 'Sign out with unsent changes?' });
	await expect(ask.getByRole('button', { name: 'Sign out and keep 1 change on this device' })).toBeVisible();
	await ask.getByRole('button', { name: 'Stay' }).click();

	await status('1 not sent').click();
	await sheet.getByRole('link', { name: 'Your drafts' }).click();
	await expect(page).toHaveURL('/drafts');
	await expect(sheet).toBeHidden();
	await page.getByRole('button', { name: 'Delete the draft' }).click();
	await expect(status('Synced')).toBeVisible();
	await status('Synced').click();
	await expect(sheet.getByText('Nothing is waiting to be sent.')).toBeVisible();
});

test('the page of the sheet says it too', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	await page.getByRole('button', { name: 'Keep a draft' }).click();
	await expect(page.getByRole('status').getByRole('link', { name: '1 not sent' })).toBeVisible();
	await page.goto('/offline/sync');
	await expect(page.getByRole('dialog', { name: 'Sync' }).getByText('1 draft is on this device only.')).toBeVisible();
});
