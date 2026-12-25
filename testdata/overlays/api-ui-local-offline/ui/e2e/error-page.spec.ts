import { expect, test, type Page } from '@playwright/test';
import { member, person, signIn } from './env';

// The generated ui/src/routes/+error.svelte (KIT-03). It is the tenant's own, so the kit's specs do not read it.

const heading = (page: Page, name: string) =>
	page.getByRole('main').getByRole('heading', { level: 1, name });

/** Waits until the device holds who is signed in, which the list of offline screens reads. */
const identityCached = (page: Page) => expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();

test('an unknown address and a page without permission are one Not found page, which leads home', async ({ page }) => {
	await signIn(page, member);
	for (const [path, status] of [
		['/no-such-page', 404],
		['/admin/users', 403]
	] as const) {
		expect((await page.goto(path))?.status()).toBe(status);
		await expect(heading(page, 'Page not found')).toBeVisible();
		await expect(page).toHaveTitle('Page not found · Happy reports');
		await expect(page.getByRole('navigation', { name: 'Primary' })).toHaveCount(0);
	}
	await page.getByRole('link', { name: 'Go to the home page' }).click();
	await expect(heading(page, 'Page not found')).toHaveCount(0);
	await expect(page).toHaveURL('/');
});

for (const status of [503, 504]) {
	test(`a page whose data answers ${status} cannot reach the server, and Try again loads it`, async ({ page }) => {
		await signIn(page, person);
		await page.goto('/account');
		await page.waitForLoadState('networkidle');
		const data = /\/account\/tokens\/__data\.json/;
		await page.route(data, (route) => route.fulfill({ status, json: { message: 'No answer.' } }));
		await page.getByRole('navigation', { name: 'Primary' }).getByRole('link', { name: 'Access tokens' }).click();
		await expect(heading(page, 'Can’t reach the server')).toBeVisible();
		await expect(page.getByText('Try again in a moment.', { exact: true })).toBeVisible();
		await expect(page.getByText('No answer.')).toHaveCount(0);
		await page.unroute(data);
		await page.getByRole('link', { name: 'Try again' }).click();
		await expect(page.getByRole('main').getByRole('heading', { level: 1, name: 'Access tokens' })).toBeVisible();
	});
}

test('a page opened without a connection says so, lists what still works, and Try again loads it', async ({ page, context }) => {
	await signIn(page, person);
	await page.goto('/account');
	await identityCached(page);
	await page.evaluate(() => Object.assign(window, { mark: 'kept' }));
	await context.setOffline(true);
	await page.getByRole('navigation', { name: 'Primary' }).getByRole('link', { name: 'Access tokens' }).click();
	await expect(heading(page, 'No connection')).toBeVisible();
	await expect(page.getByText('Try again when you’re back online.')).toBeVisible();
	const list = page.getByRole('navigation', { name: 'Available offline' });
	// The sample's screen under (offline); its list under (app) needs the server.
	await expect(list.getByRole('link', { name: 'Add item' })).toBeVisible();
	await expect(list.getByRole('link', { name: 'Items' })).toHaveCount(0);
	// Of the entries that name a permission, those that the identity on this device holds.
	await expect(list.getByRole('link', { name: 'Stock' })).toBeVisible();
	await expect(list.getByRole('link', { name: 'Vault' })).toHaveCount(0);
	await context.setOffline(false);
	await page.getByRole('link', { name: 'Try again' }).click();
	await expect(page.getByRole('main').getByRole('heading', { level: 1, name: 'Access tokens' })).toBeVisible();
	await expect(page).toHaveURL('/account/tokens');
	// The data was loaded again, not the page.
	expect(await page.evaluate(() => (window as { mark?: string }).mark)).toBe('kept');
});

test('a list of offline screens leaves out those that the person may not open', async ({ page, context }) => {
	await signIn(page, member);
	await page.goto('/');
	await identityCached(page);
	const list = page.getByRole('navigation', { name: 'Available offline' });
	await context.setOffline(true);
	await page.getByRole('navigation', { name: 'Primary' }).getByRole('link', { name: 'Account' }).click();
	await expect(heading(page, 'No connection')).toBeVisible();
	await expect(list.getByRole('link')).toHaveText(['Sync', 'Add item']);
	await context.setOffline(false);
	// The worker keeps this page for whoever uses the device next: it lists what everyone may open.
	await page.goto('/offline/page');
	await expect(list.getByRole('link')).toHaveText(['Sync', 'Add item']);
});
