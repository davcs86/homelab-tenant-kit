import { createHash } from 'node:crypto';
import { expect, test } from './reference';

// /login, signed out: as it opens, and after a refused sign-in, which keeps the username. ref-nobody holds no
// account, so the refusal counts against no one who signs in, from an address of each project's own.
test('login', async ({ page, capture }, info) => {
	expect((await page.goto('/login'))?.status()).toBe(200);
	await page.waitForLoadState('networkidle');
	await capture('01-default');

	const [a, b] = createHash('sha256').update(`login: ${info.project.name}`).digest();
	await page.setExtraHTTPHeaders({ 'x-forwarded-for': `198.18.${a}.${b}` });
	const refused = page.getByText('The username or password is not right');
	const tooMany = page.getByText(/too many/i);
	// The API refuses a sixth failed sign-in of one username within a minute; with only this page selected the six
	// projects come that quickly, so the test waits the minute out once.
	for (let attempt = 0; ; attempt++) {
		await page.getByLabel('Username').fill('ref-nobody');
		await page.getByLabel('Password').fill('not-the-password-of-anyone');
		await page.getByRole('button', { name: 'Sign in', exact: true }).click();
		await expect(refused.or(tooMany)).toBeVisible();
		if (await refused.isVisible()) break;
		expect(attempt, 'still too many failed sign-ins after waiting a minute').toBe(0);
		await page.waitForTimeout(61_000);
		await page.goto('/login');
	}
	await capture('02-refused');
});
