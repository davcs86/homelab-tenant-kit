import { admin, expect, hydrated, signIn, test } from './reference';

// The wide two-column form (DESIGN §2.1): as it opens, and after Save refuses it with every missing field named.
test('form', async ({ page, capture }) => {
	await signIn(page, admin);
	await hydrated(page, '/reference/form');
	await capture('01-default');

	await page.getByLabel('Place (optional)').fill('The north office');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByRole('alert').filter({ hasText: 'Check the fields with a message.' })).toBeVisible();
	await capture('02-refused');
});
