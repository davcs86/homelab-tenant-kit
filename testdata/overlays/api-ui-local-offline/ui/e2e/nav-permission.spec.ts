import { expect, test, type Page } from '@playwright/test';
import { member, person, signIn } from './env';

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
