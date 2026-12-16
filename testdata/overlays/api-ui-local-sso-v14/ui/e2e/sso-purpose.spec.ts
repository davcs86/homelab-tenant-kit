import { expect, test, type Page } from '@playwright/test';
import { atProvider, lastAuthorize, sessionCookie, ssoPerson } from './env';

// Kit CI's overlay (testdata/overlays/README.md): the kit's tenant purpose (spec 2026-12-09 G26) on the stub provider.
// The overlay's /invite/<token>/sso page starts it and shows the claims it opens.

const PAGE = '/invite/tok-e2e/sso';
const claimsCookie = '__Secure-reports_sso_invite';

const session = async (page: Page) =>
	(await page.context().cookies()).find((c) => c.name === sessionCookie)?.value;

async function prove(page: Page) {
	await page.goto(PAGE);
	await expect(page.getByTestId('proven')).toHaveText('Nothing proven');
	await page.getByRole('button', { name: 'Prove who you are with SSO' }).click();
}

test('a tenant purpose hands the proven claims to its page once, and signs nobody in', async ({
	page
}) => {
	const who = ssoPerson('reports-invitee');
	await atProvider(who);
	let setCookie: Promise<string> | undefined;
	page.on('response', (r) => {
		if (new URL(r.url()).pathname === '/auth/callback') {
			setCookie = r.headerValue('set-cookie').then((v) => v ?? '');
		}
	});
	await prove(page);
	await expect(page).toHaveURL(PAGE);
	await expect(page.getByTestId('proven')).toHaveText(`Proven: ${who.username} in reports-invitee`);
	const asked = await lastAuthorize();
	expect([asked.prompt, asked.max_age]).toEqual(['login', '1']);
	expect(await session(page)).toBeUndefined();

	const header = await setCookie!;
	const line = header.split('\n').find((l) => l.startsWith(`${claimsCookie}=`))!;
	expect(line).toBeDefined();
	expect(line).toContain(`Path=${PAGE}`);
	expect(line).toContain('HttpOnly');
	expect(line).toContain('Secure');
	expect(line).toContain('SameSite=Lax');
	expect(line).toContain('Max-Age=300');
	expect(line).not.toContain(who.username);
	expect(line).not.toContain(who.subject);

	// Opened once: the page cleared it, and a reload opens nothing.
	expect((await page.context().cookies()).some((c) => c.name === claimsCookie)).toBe(false);
	await page.reload();
	await expect(page.getByTestId('proven')).toHaveText('Nothing proven');

	// A client that kept the value and replays it gets nothing either: its id was spent.
	const value = line.split(';')[0];
	const replay = await page.request.get(PAGE, { headers: { cookie: value } });
	expect(await replay.text()).toContain('Nothing proven');
	expect(await replay.text()).not.toContain(who.username);
});

test("a refused proof goes back to the tenant's page with the reason, and seals nothing", async ({
	page
}) => {
	await atProvider({ ...ssoPerson(), groups: null });
	await prove(page);
	await expect(page).toHaveURL(`${PAGE}?sso=no_groups`);
	await expect(page.getByTestId('reason')).toHaveText('Refused: no_groups');
	await expect(page.getByTestId('proven')).toHaveText('Nothing proven');
	expect((await page.context().cookies()).some((c) => c.name === claimsCookie)).toBe(false);
	expect(await session(page)).toBeUndefined();
});

// Kit v1.4.2: a tenant purpose asks the provider for a fresh sign-in (prompt=login, max_age=1), and a provider sign-in
// more than 30 s older than the flow is refused back to the page, as legacy happybabytracker refused a stale invite.
test("a proof whose provider sign-in predates the flow is refused back to the tenant's page", async ({ page }) => {
	await atProvider({ ...ssoPerson('reports-invitee'), authTimeAgo: 120 });
	await prove(page);
	await expect(page).toHaveURL(`${PAGE}?sso=failed`);
	await expect(page.getByTestId('reason')).toHaveText('Refused: failed');
	await expect(page.getByTestId('proven')).toHaveText('Nothing proven');
	expect((await page.context().cookies()).some((c) => c.name === claimsCookie)).toBe(false);

	// 20 s before the flow is within the 30 s the kit allows.
	await atProvider({ ...ssoPerson('reports-invitee'), authTimeAgo: 20 });
	await prove(page);
	await expect(page).toHaveURL(PAGE);
	await expect(page.getByTestId('proven')).toContainText('Proven:');
});
