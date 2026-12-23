import { expect, test } from '@playwright/test';
import { sessionCookie } from '../env';

// The generated ui/src/error.html (KIT-03), with the API stopped: the session check fails before a page is chosen.
test('with the API down a page says that it cannot be shown, in a card with one action', async ({ page, context, baseURL }) => {
	await context.addCookies([{ name: sessionCookie, value: `${'S'.repeat(42)}A`, url: baseURL! }]);
	expect((await page.goto('/account'))?.status()).toBe(503);
	const main = page.getByRole('main');
	await expect(main.getByRole('heading', { level: 1, name: "This page can't be shown" })).toBeVisible();
	await expect(main.getByText('The service is not responding, try again soon')).toBeVisible();
	await expect(page).toHaveTitle(/^This page can't be shown · /);
	const again = main.getByRole('link', { name: 'Try again' });
	expect((await again.boundingBox())!.height).toBeGreaterThanOrEqual(44);
	await again.click();
	await expect(main.getByRole('heading', { level: 1, name: "This page can't be shown" })).toBeVisible();
});
