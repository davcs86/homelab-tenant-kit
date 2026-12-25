import { expect, test, type Page } from '@playwright/test';
import { person, signIn } from './env';

// collections.ts's unsent (kit v1.9.0): what the app keeps on this device alone is no "Synced", and not lost with a
// sign-out that does not ask. Nor does the kit's sign-out go ahead unasked where nothing can be counted; the test is not
// in the kit's offline.spec.ts, because an app may answer that case in a sign-out of its own.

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

test('signing out asks when what is saved on the device cannot be read', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/account');
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	await page.evaluate(() => {
		IDBDatabase.prototype.transaction = () => {
			throw new DOMException('gone', 'InvalidStateError');
		};
	});
	const signOut = page
		.getByRole('navigation', { name: 'Primary' })
		.getByRole('button', { name: 'Sign out' });
	const dialog = page.getByRole('alertdialog', { name: 'Sign out?' });
	await signOut.click();
	await expect(dialog).toHaveAccessibleDescription(
		'What is saved on this device can’t be read, so there may be changes that have not been sent to your account yet. They stay on this device.'
	);
	await dialog.getByRole('button', { name: 'Stay' }).click();
	await expect(dialog).toBeHidden();
	await expect(page).toHaveURL('/account');
	await signOut.click();
	await dialog.getByRole('button', { name: 'Sign out', exact: true }).click();
	await expect(page).toHaveURL('/login');
});

/** Holds one transaction over the whole store open, from another tab: no other tab's read or write is answered. */
const silence = (page: Page) =>
	page.evaluate(async () => {
		const { name } = (await indexedDB.databases()).find((d) => d.name?.includes(':u:'))!;
		const db = await new Promise<IDBDatabase>((resolve, reject) => {
			const open = indexedDB.open(name!);
			open.onsuccess = () => resolve(open.result);
			open.onerror = () => reject(open.error);
		});
		const names = [...db.objectStoreNames];
		const store = db.transaction(names, 'readwrite').objectStore(names[0]!);
		await new Promise<void>((resolve) => {
			const again = () => {
				store.count().onsuccess = () => {
					resolve();
					again();
				};
			};
			again();
		});
	});

test('a sign-out asks from the first moment, also in a store that is silent since the page was loaded', async ({
	page,
	context
}) => {
	test.setTimeout(60_000);
	await signIn(page, person);
	await page.goto('/drafts');
	const synced = (on: Page) => on.getByRole('link', { name: 'Synced' });
	await expect(synced(page)).toBeVisible();
	await silence(page);
	const other = await context.newPage();
	await other.goto('/account', { waitUntil: 'networkidle' });
	await other
		.getByRole('navigation', { name: 'Primary' })
		.getByRole('button', { name: 'Sign out' })
		.click();
	await expect(other.getByRole('alertdialog', { name: 'Sign out?' })).toBeVisible({ timeout: 20_000 });
	await expect(other).toHaveURL('/account');
	// Nobody has said yet that all is sent.
	await expect(synced(other)).toHaveCount(0);
});

test('a sign-out before the store is open waits for it, and asks', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	await page.getByRole('button', { name: 'Keep a draft' }).click();
	await expect(page.getByRole('status').getByRole('link', { name: '1 not sent' })).toBeVisible();
	let answer = () => {};
	const held = new Promise<void>((resolve) => (answer = resolve));
	await page.route('**/offline/identity', async (route) => {
		await held;
		await route.continue();
	});
	const asked = page.waitForRequest('**/offline/identity');
	await page.goto('/account');
	await asked;
	await page
		.getByRole('navigation', { name: 'Primary' })
		.getByRole('button', { name: 'Sign out' })
		.click();
	answer();
	const ask = page.getByRole('alertdialog', { name: 'Sign out with unsent changes?' });
	await expect(ask).toBeVisible();
	await expect(page).toHaveURL('/account');
});
