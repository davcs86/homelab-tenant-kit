import { expect, test, type Page } from '@playwright/test';
import { adminSkipReason, member, person, signIn } from './env';

// NavEntry's permission (KIT-25), in the layout the server renders and in the one drawn from the identity on the device.

async function entries(page: Page, path: string): Promise<string[]> {
	await page.goto(path);
	const nav = page.getByRole('navigation', { name: 'Primary' });
	await expect(nav.getByRole('link', { name: 'Items', exact: true })).toBeVisible();
	return (await nav.getByRole('link').allTextContents()).map((text) => text.trim());
}

for (const path of ['/account', '/offline/sync']) {
	test(`${path}: an entry with a permission is there for a person whose role holds it`, async ({ page }) => {
		await signIn(page, person);
		const shown = await entries(page, path);
		expect(shown).toEqual(expect.arrayContaining(['Items', 'Add item', 'Stock']));
		expect(shown).not.toContain('Vault');
	});

	test(`${path}: a person without a role gets the entries that name no permission`, async ({ page }) => {
		await signIn(page, member);
		const shown = await entries(page, path);
		expect(shown).toEqual(expect.arrayContaining(['Items', 'Add item']));
		expect(shown).not.toContain('Stock');
		expect(shown).not.toContain('Vault');
	});
}

test('the entries of nav.ts stand before the kit\'s, the kit\'s before Change theme and Sign out', async ({ page }) => {
	await signIn(page, person);
	const own = ['Home', 'Items', 'Add item', 'Stock'];
	const users = (await adminSkipReason(page)) === undefined ? ['Users', 'Roles'] : [];
	expect(await entries(page, '/account')).toEqual(['Happy reports', ...own, 'Account', 'Access tokens', ...users]);
	expect(await entries(page, '/offline/sync')).toEqual(['Happy reports', ...own, 'Account']);
	const nav = page.getByRole('navigation', { name: 'Primary' });
	await expect(nav.getByRole('button')).toHaveText(['Change theme', 'Sign out']);
});

test('entries in a group stand under its name, and a group of entries the person does not get has none', async ({ page }) => {
	await signIn(page, person);
	await entries(page, '/account');
	const nav = page.getByRole('navigation', { name: 'Primary' });
	await expect(nav.locator('[data-nav-group]')).toHaveText(['Stores']);
	await expect(nav.getByRole('group', { name: 'Stores' }).getByRole('link')).toHaveText(['Items', 'Add item']);
});

test.describe('without JavaScript', () => {
	test.use({ javaScriptEnabled: false });

	test('an (offline) screen leads to the entries that work, and to no other', async ({ page }) => {
		await signIn(page, person);
		await page.goto('/ride');
		const links = page.locator('noscript > nav a');
		await expect(links).toHaveText(['Home', 'Items', 'Account']);
		await links.filter({ hasText: 'Items' }).click();
		await expect(page).toHaveURL('/items');
	});
});
