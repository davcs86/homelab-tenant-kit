import { admin, expect, hydrated, signIn, test } from './reference';

// The kit's SetPasswordForm on a page outside the shell: as it opens, and after it refuses a short password.
test('set-password', async ({ page, capture }) => {
	await signIn(page, admin);
	await hydrated(page, '/reference/set-password');
	await capture('01-default');

	await page.getByLabel('New password').fill('too-short');
	await page.getByLabel('Repeat the password').fill('too-short');
	await page.getByRole('button', { name: 'Set password' }).click();
	await expect(page.getByLabel('New password')).toHaveAccessibleDescription(
		'Use at least 16 characters'
	);
	await capture('02-refused');
});
