import { expect, test } from '@playwright/test';
import { sessionCookie } from '../env';

// The generated ui/src/error.html (KIT-03), with the API stopped: the session check fails before a page is chosen.
test('with the API down a page says that it cannot be shown, in a card with one action', async ({ page, context, baseURL }) => {
	// The https address: a __Host- cookie is refused for an http one, and a browser sends it to localhost all the same.
	const url = baseURL!.replace('http:', 'https:');
	await context.addCookies([{ name: sessionCookie, value: `${'S'.repeat(42)}A`, url }]);
	expect((await page.goto('/account'))?.status()).toBe(503);
	const main = page.getByRole('main');
	await expect(main.getByRole('heading', { level: 1, name: 'This page can’t be shown' })).toBeVisible();
	await expect(main.getByText('Something went wrong on our side. Try again in a moment.')).toBeVisible();
	await expect(page).toHaveTitle('This page can’t be shown · Happy reports');
	const again = main.getByRole('link', { name: 'Try again' });
	expect((await again.boundingBox())!.height).toBeGreaterThanOrEqual(44);
	await again.click();
	await expect(main.getByRole('heading', { level: 1, name: 'This page can’t be shown' })).toBeVisible();
});
