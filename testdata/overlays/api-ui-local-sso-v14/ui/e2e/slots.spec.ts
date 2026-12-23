import { expect, test } from '@playwright/test';
import { memberRole, person, personRole, signIn } from './env';

// Kit CI's overlay (testdata/overlays/README.md): the v1.4 slots, each replaced by the overlay's own.

test('the layout slot draws the shell, handed the signed-in user', async ({ page }) => {
	await signIn(page, person);
	await expect(page.getByTestId('tenant-layout')).toHaveText(`Tenant layout for ${person.username}`);
	await expect(page.getByRole('navigation', { name: 'Primary' })).toBeVisible();
});

test('an account section follows the kit sections, with what its load returned, and stands right from 1280 px', async ({
	page
}) => {
	await page.setViewportSize({ width: 1279, height: 800 });
	await signIn(page, person);
	await page.goto('/account');
	const own = page.getByText('Tenant section', { exact: true });
	await expect(own).toBeVisible();
	await expect(page.getByTestId('tenant-section')).toHaveText(`Loaded for ${person.username}`);
	const kit = page.getByText('Change password', { exact: true }).first();
	await expect(kit).toBeVisible();
	expect((await own.boundingBox())!.y).toBeGreaterThan((await kit.boundingBox())!.y);
	await page.setViewportSize({ width: 1280, height: 800 });
	expect((await own.boundingBox())!.x).toBeGreaterThan((await kit.boundingBox())!.x + 448);
});

test('the tenant handle runs after the session is read and before the sign-in redirect', async ({
	page,
	request
}) => {
	const anonymous = await request.get('/tenant-handle', { maxRedirects: 0 });
	expect(anonymous.status()).toBe(200);
	expect(await anonymous.text()).toBe('anonymous');
	await signIn(page, person);
	expect(await (await page.request.get('/tenant-handle')).text()).toBe(person.username);
});

test('ui.e2e_role gives the tests reader, not member, which the handle confines', () => {
	expect(memberRole).toBe('reader');
	// admin manages users, except under the role set without user administration.
	expect(['admin', 'owner', 'reader']).toContain(personRole);
});
