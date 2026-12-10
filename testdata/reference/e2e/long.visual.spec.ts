import { admin, expect, hydrated, signIn, test } from './reference';

// A page longer than the screen, at 100 % and at 200 % text; neither scrolls sideways.
test('long', async ({ page, capture }) => {
	await signIn(page, admin);
	await hydrated(page, '/reference/long');
	const sideways = () =>
		page.evaluate(() => document.scrollingElement!.scrollWidth - window.innerWidth);
	expect(
		await page.evaluate(() => document.scrollingElement!.scrollHeight - window.innerHeight),
		'longer than the screen'
	).toBeGreaterThan(0);
	expect(await sideways(), 'sideways scroll at 100 % text').toBeLessThanOrEqual(0);
	await capture('01-default');

	await page.evaluate(() => (document.documentElement.style.fontSize = '200%'));
	expect(await sideways(), 'sideways scroll at 200 % text').toBeLessThanOrEqual(0);
	// The top of the page: the whole of it at 200 % is checked above, and would cost the baselines' budget twice over.
	await capture('02-text-200', { fullPage: false });
});
