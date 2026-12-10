import { admin, hydrated, signIn, test } from './reference';

// The kit's LoginScreen from props on the tenant's own page, outside the shell: password only.
test('sign-in', async ({ page, capture }) => {
	await signIn(page, admin);
	await hydrated(page, '/reference/sign-in');
	await capture('01-default');
});
