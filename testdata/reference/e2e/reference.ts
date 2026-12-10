import AxeBuilder from '@axe-core/playwright';
import { appendFileSync } from 'node:fs';
import { basename } from 'node:path';
import { expect, test as base, type Locator, type Page } from '@playwright/test';

// The reference tenant's capture: scripts/reference-tenant.sh starts the API and the UI, makes ref-admin and
// ref-member with random passwords, and sets these.
function required(name: string): string {
	const value = process.env[name];
	if (!value)
		throw new Error(`${name} is not set; run the reference through scripts/reference-tenant.sh`);
	return value;
}

/** The only administrator. */
export const admin = { username: 'ref-admin', password: required('REFERENCE_ADMIN_PASSWORD') };
/** Holds the role without user administration. */
export const member = { username: 'ref-member', password: required('REFERENCE_MEMBER_PASSWORD') };

/** The browser's clock in every state: what a page computes from "now" is the same on every run. */
export const FIXED_NOW = new Date('2026-12-01T12:00:00Z');
const DAY = 24 * 60 * 60 * 1000;

/** Whether the project is the phone's (390 px): the tab bar and the More sheet instead of the side navigation. */
export const isPhone = (page: Page) => (page.viewportSize()?.width ?? 0) < 768;

/** mask: elements drawn as boxes (each listed in the README); fullPage: false captures the viewport only. */
export type Capture = (
	state: string,
	options?: { mask?: Locator[]; fullPage?: boolean }
) => Promise<void>;

/**
 * capture(state) compares the page as it stands with baselines/<project>/<page>/<state>.png, <page> being the spec's
 * name, and runs axe on it. A difference or a violation does not stop the test: the next states are still compared,
 * and the test fails at its end naming each one. Only a mask listed in testdata/reference/README.md may be passed.
 */
export const test = base.extend<{ capture: Capture }>({
	page: async ({ page }, use) => {
		await page.clock.setFixedTime(FIXED_NOW);
		await use(page);
	},
	capture: async ({ page }, use, info) => {
		const pageName = basename(info.file, '.visual.spec.ts');
		const problems: string[] = [];
		await use(async (state, options = {}) => {
			const id = `${info.project.name}/${pageName}/${state}.png`;
			// The product font loaded, no hover under the pointer, and the page at its top.
			await page.evaluate(() => document.fonts.ready);
			await page.mouse.move(0, 0);
			await page.evaluate(() => window.scrollTo(0, 0));
			appendFileSync(required('REFERENCE_SEEN'), `${id}\n`);
			// A whole page is captured in a viewport as tall as the page, so the phone's tab bar, the side
			// navigation and any sheet sit where they would on a screen that tall, not over the page's middle.
			const fullPage = options.fullPage ?? true;
			const size = page.viewportSize()!;
			const height = await page.evaluate(() => document.documentElement.scrollHeight);
			const grown = fullPage && height > size.height;
			if (grown) await page.setViewportSize({ width: size.width, height });
			try {
				await expect(page).toHaveScreenshot([pageName, `${state}.png`], {
					fullPage,
					mask: options.mask
				});
			} catch (e) {
				appendFileSync(required('REFERENCE_DIFFS'), `${id}\n`);
				problems.push(`${id}: ${(e as Error).message}`);
			} finally {
				if (grown) await page.setViewportSize(size);
			}
			const { violations } = await new AxeBuilder({ page }).analyze();
			for (const v of violations) {
				problems.push(`${id}: axe ${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`);
			}
		});
		if (problems.length > 0) throw new Error(problems.join('\n\n'));
	}
});

export { expect };

export async function signIn(page: Page, who: { username: string; password: string }) {
	await page.goto('/login');
	await page.getByLabel('Username').fill(who.username);
	await page.getByLabel('Password').fill(who.password);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();
	await expect(page).toHaveURL('/');
}

/** Loads path and waits for the app to hydrate, so a click opens a sheet rather than following its link. */
export async function hydrated(page: Page, path: string) {
	expect((await page.goto(path))?.status(), path).toBe(200);
	await page.waitForLoadState('networkidle');
}

/** Opens the dialog of that name by clicking trigger, retried until it shows. */
export async function dialog(
	page: Page,
	trigger: () => Locator,
	name: string,
	role: 'dialog' | 'alertdialog' = 'dialog'
): Promise<Locator> {
	const sheet = page.getByRole(role, { name, exact: true });
	await expect(async () => {
		if (!(await sheet.isVisible())) await trigger().click();
		await expect(sheet).toBeVisible({ timeout: 1000 });
	}).toPass();
	return sheet;
}

/**
 * The server renders dates from its own clock, which the browser's fixed one does not reach: each <time> on the page
 * is rewritten to the date it would show were the server's "now" FIXED_NOW, as many days ahead as it is now. Called
 * right before each capture that shows one. Listed in testdata/reference/README.md.
 */
export async function serverDatesAtFixedNow(page: Page) {
	const now = Date.now();
	await page.locator('time[datetime]').evaluateAll(
		(times, { now, fixed, day }) => {
			const format = new Intl.DateTimeFormat('en-US', { dateStyle: 'medium', timeZone: 'UTC' });
			for (const t of times) {
				const days = Math.round((Date.parse(t.getAttribute('datetime')!) - now) / day);
				t.textContent = format.format(new Date(fixed + days * day));
			}
		},
		{ now, fixed: FIXED_NOW.getTime(), day: DAY }
	);
}

/** Puts the record list in a known state, through its control endpoint, from the signed-in page. */
export async function records(page: Page, state: 'empty' | 'seeded' | 'fail-next') {
	const status = await page.evaluate(
		async (state) =>
			(
				await fetch('/reference/records/control', {
					method: 'POST',
					headers: { 'content-type': 'application/json' },
					body: JSON.stringify({ state })
				})
			).status,
		state
	);
	expect(status, `records ${state}`).toBe(200);
}
