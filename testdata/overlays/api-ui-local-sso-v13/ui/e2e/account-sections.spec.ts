import { expect, test } from '@playwright/test';
import { member, origin, person, signIn } from './env';

// Kit CI's overlay (testdata/overlays/README.md): kit v1.4.2's account-section actions and visibility.

test("a section's action answers the section only, never the password card", async ({ page }) => {
	await signIn(page, person);
	await page.goto('/account');
	const nickname = page.getByLabel('Nickname');
	await nickname.fill('Ada');
	await page.getByRole('button', { name: 'Save nickname' }).click();
	await expect(page).toHaveURL('/account?/nickname.save');
	await expect(page.getByText('Nickname saved: Ada')).toBeVisible();
	await expect(page.getByText('Your password has been changed.')).toHaveCount(0);

	await page.goto('/account');
	await page.getByRole('button', { name: 'Save nickname' }).click();
	await expect(page.getByText('Enter a nickname')).toHaveCount(1);
	await expect(page.getByText('Your password has been changed.')).toHaveCount(0);
});

test('a section visible to people with a role is drawn for them, with its own action', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/account');
	await expect(page.getByTestId('with-role')).toHaveText(`Shown to ${person.username}, who holds a role`);
	await page.getByRole('button', { name: 'Ping' }).click();
	await expect(page.getByText('Pinged')).toBeVisible();
});

test("a section stands right from 1280 px, and left with column 'main'", async ({ page }) => {
	await page.setViewportSize({ width: 1280, height: 800 });
	await signIn(page, person);
	await page.goto('/account');
	const x = async (title: string) =>
		(await page.getByText(title, { exact: true }).first().boundingBox())!.x;
	const left = await x('Change password');
	expect(await x('With a role')).toBe(left);
	expect(await x('Nickname')).toBeGreaterThan(left + 448);
});

test('a person the section is hidden from does not see it, and its action answers 404', async ({ page }) => {
	await signIn(page, member);
	await page.goto('/account');
	await expect(page.getByText('Nickname', { exact: true }).first()).toBeVisible();
	await expect(page.getByTestId('with-role')).toHaveCount(0);
	await expect(page.getByText('With a role', { exact: true })).toHaveCount(0);
	const res = await page.request.post('/account?/with-role.ping', {
		form: {},
		headers: { origin, accept: 'application/json', 'x-sveltekit-action': 'true' },
		maxRedirects: 0
	});
	expect(res.status()).toBe(404);
});
