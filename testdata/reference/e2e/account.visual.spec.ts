import { admin, expect, hydrated, signIn, test } from './reference';

// /account: as it opens; after a password change (changed back afterwards, uncaptured); and the outcome the single
// sign-on callback redirects to after a link (/account?sso=linked), reached at that address so no account changes.
test('account', async ({ page, capture }) => {
	await signIn(page, admin);
	await hydrated(page, '/account');
	await capture('01-default');

	const change = async (from: string, to: string) => {
		await page.getByLabel('Current password').fill(from);
		await page.getByLabel('New password', { exact: true }).fill(to);
		await page.getByLabel('Repeat the new password').fill(to);
		await page.getByRole('button', { name: 'Change password' }).click();
		await expect(page.getByText('Your password has been changed.')).toBeVisible();
		await expect(page.getByLabel('Current password')).toHaveValue('');
	};
	const next = `${admin.password}-next`;
	await change(admin.password, next);
	try {
		await capture('02-saved');
	} finally {
		await hydrated(page, '/account');
		await change(next, admin.password);
	}

	await hydrated(page, '/account?sso=linked');
	await expect(page.getByText('Your account is linked to single sign-on.')).toBeVisible();
	await capture('03-sso-linked');
});
