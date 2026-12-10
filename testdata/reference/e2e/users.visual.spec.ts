import { type Page } from '@playwright/test';
import { admin, dialog, expect, hydrated, member, signIn, test } from './reference';

// /admin/users as ref-admin, the only administrator: the list, the Add user sheet, its refusal of a username that
// is taken, the Roles sheet, and the lock-out of disabling the last administrator. None of them changes a user.
const row = (page: Page, username: string) =>
	page
		.getByRole('row')
		.filter({ has: page.getByRole('rowheader', { name: username, exact: true }) });

test('users', async ({ page, capture }) => {
	await signIn(page, admin);
	await hydrated(page, '/admin/users');
	await expect(row(page, admin.username)).toContainText('Active');
	await expect(row(page, member.username)).toContainText('Active');
	await capture('01-list');

	const add = await dialog(
		page,
		() => page.getByRole('link', { name: 'Add user', exact: true }),
		'Add user'
	);
	await capture('02-add-user-sheet');

	// A fixed password of fixed length: its dots are the same on every run. The username is taken, so nothing is made.
	await add.getByLabel('Username').fill(member.username);
	await add.getByLabel('Password', { exact: true }).fill('reference-password-1');
	await add.getByLabel('Repeat the password').fill('reference-password-1');
	await add.getByRole('button', { name: 'Create user' }).click();
	await expect(add.getByRole('alert')).toBeVisible();
	await capture('03-refused');

	await hydrated(page, '/admin/users');
	await dialog(
		page,
		() => page.getByRole('button', { name: `Edit roles for ${member.username}`, exact: true }),
		`Roles for ${member.username}`
	);
	await capture('04-roles-sheet');

	await hydrated(page, '/admin/users');
	await page.getByRole('button', { name: `Disable ${admin.username}`, exact: true }).click();
	await expect(page.getByRole('alert')).toHaveText(/would leave no one able to manage users/);
	await capture('05-lock-out');
	await page.reload();
	await expect(row(page, admin.username)).toContainText('Active');
});
