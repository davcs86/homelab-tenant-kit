import { admin, signIn, test } from './reference';

// The kit's home page in the shell, signed in as the administrator.
test('home', async ({ page, capture }) => {
	await signIn(page, admin);
	await page.waitForLoadState('networkidle');
	await capture('01-default');
});
