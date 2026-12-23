import { admin, expect, hydrated, signIn, test } from './reference';

// /account: as it opens, with one signed-in device; after a password change (changed back afterwards, uncaptured); and
// linked to single sign-on with three devices, from props, so no account changes.
test('account', async ({ page, capture }) => {
	await signIn(page, admin);
	// The sessions of the specs before this one: their rows say how long ago they were used, by the server's clock.
	const { origin } = new URL(page.url());
	const ended = await page.request.post('/account?/devices.signout_others', {
		headers: { origin },
		form: { confirmed: 'yes' }
	});
	expect(ended.status()).toBe(200);
	await hydrated(page, '/account');
	await expect(page.getByText('No other devices are signed in.')).toBeVisible();
	await capture('01-default');

	const change = async (from: string, to: string) => {
		await page.getByLabel('Current password').fill(from);
		await page.getByLabel('New password', { exact: true }).fill(to);
		await page.getByLabel('Repeat the new password').fill(to);
		await page.getByRole('button', { name: 'Change password' }).click();
		await expect(page.getByText('Password changed')).toBeVisible();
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

	await hydrated(page, '/reference/account');
	await expect(page.getByText('This account is linked to single sign-on.')).toBeVisible();
	await expect(page.getByText('Last active 3 hours ago')).toBeVisible();
	await capture('03-sso-linked');
});
