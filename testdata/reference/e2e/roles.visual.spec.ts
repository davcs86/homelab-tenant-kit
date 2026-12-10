import { admin, hydrated, signIn, test } from './reference';

// /admin/roles: the roles api/acl/roles.yaml declares, with their permissions.
test('roles', async ({ page, capture }) => {
	await signIn(page, admin);
	await hydrated(page, '/admin/roles');
	await capture('01-default');
});
