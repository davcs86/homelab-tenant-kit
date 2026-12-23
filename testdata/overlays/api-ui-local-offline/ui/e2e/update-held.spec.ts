import { expect, test, type BrowserContext, type Page } from '@playwright/test';
import { person, signIn } from './env';

// hold() of the offline library (KIT-57), called by the overlay's /ride: no update reloads a tab that runs something.

const update = (page: Page) => page.getByRole('button', { name: 'Update ready' });
const marked = (page: Page) => page.evaluate(() => (window as { mark?: string }).mark);
const openSheet = (page: Page) => page.getByRole('link', { name: 'Synced' }).click();
const closeSheet = (page: Page) => page.getByRole('button', { name: 'Done' }).click();

/** /ride under the kit's worker, a newer one waiting. */
async function ride(page: Page): Promise<void> {
	await signIn(page, person);
	await page.evaluate(async () => void (await navigator.serviceWorker.ready));
	await page.goto('/ride');
	await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true);
	await page.evaluate(async () => {
		Object.assign(window, { mark: 'kept' });
		const reg = await navigator.serviceWorker.register('/service-worker.js?e2e=newer', { type: 'module' });
		while (reg.waiting?.state !== 'installed') await new Promise((resolve) => setTimeout(resolve, 50));
	});
}

/** Keeps the old worker at work, so the browser does not let the newer one take over. */
async function holdBack(page: Page, context: BrowserContext): Promise<void> {
	const old = context.serviceWorkers().find((w) => w.url().endsWith('/service-worker.js'))!;
	await old.evaluate(() =>
		self.addEventListener('message', (event) =>
			(event as MessageEvent & { waitUntil: (p: Promise<void>) => void }).waitUntil(new Promise(() => undefined))
		)
	);
	await page.evaluate(async () => (await navigator.serviceWorker.getRegistration())!.active!.postMessage('work'));
}

test('while a screen holds the page the sheet says its sentence, and offers the update after the release', async ({ page }) => {
	await ride(page);
	await page.getByRole('button', { name: 'Start ride' }).click();
	await openSheet(page);
	await expect(page.getByText('An update is ready. Finish your ride first.')).toBeVisible();
	await expect(update(page)).toHaveCount(0);
	await closeSheet(page);
	await page.getByRole('button', { name: 'Stop' }).click();
	await openSheet(page);
	await expect(page.getByText('Finish your ride first.')).toHaveCount(0);
	expect(await marked(page)).toBe('kept');
	await Promise.all([page.waitForEvent('load'), update(page).click()]);
	expect(await marked(page)).toBeUndefined();
});

test('what starts after the tap is not reloaded, by the limit or by the worker', async ({ page, context }) => {
	await ride(page);
	await holdBack(page, context);
	await openSheet(page);
	await update(page).click();
	// The sheet stays while the update runs, so only the app itself can start something under it.
	await page.evaluate(() => void (window as unknown as { start: () => void }).start());
	await page.waitForTimeout(4000);
	expect(await marked(page), 'the page reloaded under the ride').toBe('kept');
	await expect(page.getByRole('button', { name: 'Done' })).toBeEnabled();
	await expect(page.getByText('An update is ready. You can apply it when you are done here.')).toBeVisible();
	await expect(update(page)).toHaveCount(0);
});
