import { expect, test, type Page } from '@playwright/test';
import { member, person, signIn } from './env';

// collections.ts's unsent (kit v1.9.0): what the app keeps on this device alone is no "Synced", and not lost with a
// sign-out that does not ask. Nor does the kit's sign-out go ahead unasked where nothing can be counted; the test is not
// in the kit's offline.spec.ts, because an app may answer that case in a sign-out of its own.

test('what only the app holds is not "Synced": the status counts it, the sheet leads to it, signing out asks', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	const status = (word: string) => page.getByRole('status').getByRole('link', { name: word, exact: true });
	await expect(status('Synced')).toBeVisible();
	await page.getByRole('button', { name: 'Keep a draft' }).click();
	await expect(status('1 not sent')).toBeVisible();

	// On another page, drawn by the server, too.
	await page.goto('/account');
	await status('1 not sent').click();
	const sheet = page.getByRole('dialog', { name: 'Sync' });
	await expect(sheet.getByText('1 draft is on this device only.')).toBeVisible();
	await expect(sheet.getByText('Nothing is waiting to be sent.')).toHaveCount(0);
	await sheet.getByRole('button', { name: 'Done' }).click();
	await expect(sheet).toBeHidden();

	await page.getByRole('navigation', { name: 'Primary' }).getByRole('button', { name: 'Sign out' }).click();
	const ask = page.getByRole('alertdialog', { name: 'Sign out with unsent changes?' });
	await expect(ask.getByRole('button', { name: 'Sign out and keep 1 change on this device' })).toBeVisible();
	// And what it is, in the app's words.
	await expect(ask).toHaveAccessibleDescription(
		'1 change has not been sent to your account yet. 1 draft is on this device only.'
	);
	await ask.getByRole('button', { name: 'Stay' }).click();

	await status('1 not sent').click();
	await sheet.getByRole('link', { name: 'Your drafts' }).click();
	await expect(page).toHaveURL('/drafts');
	await expect(sheet).toBeHidden();
	await page.getByRole('button', { name: 'Delete the draft' }).click();
	await expect(status('Synced')).toBeVisible();
	await status('Synced').click();
	await expect(sheet.getByText('Nothing is waiting to be sent.')).toBeVisible();
});

test('the page of the sheet says it too', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	await page.getByRole('button', { name: 'Keep a draft' }).click();
	await expect(page.getByRole('status').getByRole('link', { name: '1 not sent' })).toBeVisible();
	await page.goto('/offline/sync');
	await expect(page.getByRole('dialog', { name: 'Sync' }).getByText('1 draft is on this device only.')).toBeVisible();
});

const signOutButton = (page: Page) =>
	page.getByRole('navigation', { name: 'Primary' }).getByRole('button', { name: 'Sign out' });

/** How many people the device's record names. */
const recorded = (page: Page) =>
	page.evaluate(async () => {
		const { name } = (await indexedDB.databases()).find((d) => d.name?.endsWith(':kit'))!;
		return new Promise<number>((resolve, reject) => {
			const open = indexedDB.open(name!);
			open.onerror = () => reject(open.error);
			open.onsuccess = () => {
				const count = open.result.transaction('identity').objectStore('identity').count();
				count.onsuccess = () => {
					open.result.close();
					resolve(count.result);
				};
			};
		});
	});

/** Without a connection no screen of the person who signed out opens. */
async function opensForNobody(page: Page) {
	await page.context().setOffline(true);
	await page.goto('/drafts');
	await expect(page.getByRole('heading', { level: 1, name: 'Sign in needs a connection' })).toBeVisible();
	await page.context().setOffline(false);
}

test('signing out asks when what is saved on the device cannot be read', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/account');
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	await page.evaluate(() => {
		IDBDatabase.prototype.transaction = () => {
			throw new DOMException('gone', 'InvalidStateError');
		};
	});
	const signOut = signOutButton(page);
	const dialog = page.getByRole('alertdialog', { name: 'Sign out?' });
	await signOut.click();
	await expect(dialog).toHaveAccessibleDescription(
		'What is saved on this device can’t be read, so there may be changes that have not been sent to your account yet. They stay on this device.'
	);
	await dialog.getByRole('button', { name: 'Stay' }).click();
	await expect(dialog).toBeHidden();
	await expect(page).toHaveURL('/account');
	await signOut.click();
	await dialog.getByRole('button', { name: 'Sign out', exact: true }).click();
	await expect(page).toHaveURL('/login');
	await opensForNobody(page);
	// What stayed opens again for the person once the server has named them.
	await signIn(page, person);
	await page.goto('/drafts');
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	await page.context().setOffline(true);
	await page.goto('/drafts');
	await expect(page.getByRole('button', { name: 'Keep a draft' })).toBeVisible();
	await page.context().setOffline(false);
});

test('signing out asks when the storage does not open, and leaves nobody signed in', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	await page.addInitScript(() => {
		if (location.pathname !== '/account') return;
		indexedDB.open = () => {
			throw new DOMException('blocked', 'SecurityError');
		};
	});
	await page.goto('/account');
	await expect(page.getByText('This device’s storage is not available to this app.')).toBeVisible();
	const dialog = page.getByRole('alertdialog', { name: 'Sign out?' });
	await signOutButton(page).click();
	await expect(dialog).toBeVisible();
	await expect(page).toHaveURL('/account');
	await dialog.getByRole('button', { name: 'Sign out', exact: true }).click();
	await expect(page).toHaveURL('/login');
	await opensForNobody(page);
});

test('signing out leaves nobody signed in when all is sent but the storage refuses to delete it', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	await page.evaluate(() => {
		indexedDB.deleteDatabase = () => {
			throw new DOMException('refused', 'UnknownError');
		};
	});
	await signOutButton(page).click();
	await expect(page).toHaveURL('/login');
	await opensForNobody(page);
});

test('a tab opened while the sign-out is under way brings nobody back', async ({ page, context }) => {
	await signIn(page, person);
	await page.goto('/account');
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	let answer = () => {};
	const held = new Promise<void>((resolve) => (answer = resolve));
	await page.route('**/logout', async (route) => {
		await held;
		await route.continue();
	});
	const asked = page.waitForRequest('**/logout');
	await signOutButton(page).click();
	await asked;
	// The session is still there, so the server names the person to this tab.
	const other = await context.newPage();
	await other.goto('/drafts');
	await expect.poll(() => recorded(other)).toBe(1);
	answer();
	await expect(page).toHaveURL('/login');
	await opensForNobody(page);
});

/** A tab that has asked who is signed in, and gets that answer only once the returned function is called. */
async function tabThatWaits(page: Page) {
	const tab = await page.context().newPage();
	// The answer still comes in time, however slow the machine is.
	await tab.addInitScript(() => {
		AbortSignal.timeout = () => new AbortController().signal;
	});
	let answer = () => {};
	const held = new Promise<void>((resolve) => (answer = resolve));
	let given = () => {};
	const has = new Promise<void>((resolve) => (given = resolve));
	await tab.route('**/offline/identity', async (route) => {
		const answered = await route.fetch();
		const body = await answered.body();
		given();
		await held;
		// Without its cookie, which would end the session of whoever has signed in since.
		await route.fulfill({ status: answered.status(), contentType: 'application/json', body });
	}, { times: 1 });
	await tab.goto('/drafts');
	await has;
	return { tab, answer };
}

test('a tab that asked before the sign-out opens for nobody after it, and takes no draft', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	const { tab, answer } = await tabThatWaits(page);
	await signOutButton(page).click();
	await expect(page).toHaveURL('/login');
	answer();
	await expect(tab).toHaveURL('/login?next=%2Fdrafts');
	const stores = await tab.evaluate(async () => (await indexedDB.databases()).filter((d) => d.name?.includes(':u:')));
	expect(stores).toEqual([]);
	await opensForNobody(page);
});

test('a tab that asked before the sign-out does not take the place of who signed in after it', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	await page.getByRole('button', { name: 'Keep a draft' }).click();
	await expect(page.getByRole('status').getByRole('link', { name: '1 not sent' })).toBeVisible();
	const { tab, answer } = await tabThatWaits(page);
	await page.getByRole('button', { name: 'Delete the draft' }).click();
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	await signOutButton(page).click();
	await expect(page).toHaveURL('/login');
	await signIn(page, member);
	await page.goto('/drafts');
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	const named = () =>
		page.evaluate(async () => {
			const { name } = (await indexedDB.databases()).find((d) => d.name?.endsWith(':kit'))!;
			return new Promise<string[]>((resolve, reject) => {
				const open = indexedDB.open(name!);
				open.onerror = () => reject(open.error);
				open.onsuccess = () => {
					const all = open.result.transaction('identity').objectStore('identity').getAll();
					all.onsuccess = () => {
						open.result.close();
						resolve(all.result.map((r: { username: string }) => r.username));
					};
				};
			});
		});
	expect(await named()).toEqual([member.username]);
	answer();
	await expect(tab).toHaveURL('/login?next=%2Fdrafts');
	expect(await named()).toEqual([member.username]);
	await tab.goto('/drafts');
	await expect(tab.getByRole('link', { name: 'Synced' })).toBeVisible();
	expect(await named()).toEqual([member.username]);
});

test('a sign-out leaves nobody signed in, though the server never named who signed out', async ({ page, context }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	// The session of the first person has run out, and the next one's name never comes.
	await context.clearCookies();
	await page.route('**/offline/identity', (route) => route.fulfill({ status: 503 }));
	await signIn(page, member);
	await page.goto('/account', { waitUntil: 'networkidle' });
	await expect(page.getByRole('link', { name: 'Synced' })).toHaveCount(0);
	await signOutButton(page).click();
	await expect(page).toHaveURL('/login');
	await page.unroute('**/offline/identity');
	await opensForNobody(page);
});

test('Sign out stays busy until its answer comes: a second tap asks nothing', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/account');
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	let answer = () => {};
	const held = new Promise<void>((resolve) => (answer = resolve));
	await page.route('**/logout', async (route) => {
		await held;
		await route.continue();
	});
	// Playwright's own calls wait for the page to have gone, so the page taps and tells by itself.
	const seen: string[] = [];
	page.on('console', (m) => m.text().startsWith('busy') && seen.push(m.text()));
	await page.evaluate(() => {
		const entry = document.querySelector<HTMLElement>('nav [action="/logout"] button')!;
		const look = () => {
			const asks = [...document.querySelectorAll('[role="alertdialog"], [role="alert"]')];
			console.log(['busy', entry.ariaBusy, ...asks.map((el) => el.textContent?.trim())].join(' '));
		};
		const { submit } = HTMLFormElement.prototype;
		HTMLFormElement.prototype.submit = function () {
			submit.call(this);
			setTimeout(() => entry.click(), 200);
			// The second is longer than the question takes.
			for (const ms of [300, 4_000, 4_300]) setTimeout(look, ms);
			// Before the third the page is shown again, as Back does.
			setTimeout(() => dispatchEvent(new PageTransitionEvent('pageshow', { persisted: true })), 4_100);
		};
	});
	await signOutButton(page).click();
	await expect.poll(() => seen, { timeout: 10_000 }).toHaveLength(3);
	expect(seen).toEqual(['busy true', 'busy true', 'busy false']);
	answer();
	await expect(page).toHaveURL('/login');
});

test('a sign-out that comes to nothing signs nobody out later, when its tab closes', async ({ page, context }) => {
	test.setTimeout(60_000);
	await signIn(page, person);
	await page.goto('/account');
	await expect(page.getByRole('link', { name: 'Synced' })).toBeVisible();
	await page.route('**/logout', (route) => route.abort('aborted'));
	const failed = page.waitForEvent('requestfailed');
	await signOutButton(page).click();
	await failed;
	await expect(signOutButton(page)).not.toHaveAttribute('aria-busy', 'true', { timeout: 15_000 });
	await expect(page).toHaveURL('/account');
	const other = await context.newPage();
	await other.goto('/drafts');
	await expect(other.getByRole('link', { name: 'Synced' })).toBeVisible();
	await page.goto('about:blank');
	await context.setOffline(true);
	await other.goto('/drafts');
	await expect(other.getByRole('button', { name: 'Keep a draft' })).toBeVisible();
	await context.setOffline(false);
});

test('"Sign out and keep" leaves nobody signed in, and what stayed opens again after a sign-in', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	await page.getByRole('button', { name: 'Keep a draft' }).click();
	await expect(page.getByRole('status').getByRole('link', { name: '1 not sent' })).toBeVisible();
	await signOutButton(page).click();
	await page.getByRole('button', { name: 'Sign out and keep 1 change on this device' }).click();
	await expect(page).toHaveURL('/login');
	await opensForNobody(page);
	await signIn(page, person);
	await page.goto('/drafts');
	await expect(page.getByRole('button', { name: 'Delete the draft' })).toBeVisible();
	await expect(page.getByRole('status').getByRole('link', { name: '1 not sent' })).toBeVisible();
});

/** Holds one transaction over the whole store open, from another tab: no other tab's read or write is answered. */
const silence = (page: Page) =>
	page.evaluate(async () => {
		const { name } = (await indexedDB.databases()).find((d) => d.name?.includes(':u:'))!;
		const db = await new Promise<IDBDatabase>((resolve, reject) => {
			const open = indexedDB.open(name!);
			open.onsuccess = () => resolve(open.result);
			open.onerror = () => reject(open.error);
		});
		const names = [...db.objectStoreNames];
		const store = db.transaction(names, 'readwrite').objectStore(names[0]!);
		await new Promise<void>((resolve) => {
			const again = () => {
				store.count().onsuccess = () => {
					resolve();
					again();
				};
			};
			again();
		});
	});

test('a sign-out asks from the first moment, also in a store that is silent since the page was loaded', async ({
	page,
	context
}) => {
	test.setTimeout(60_000);
	await signIn(page, person);
	await page.goto('/drafts');
	const synced = (on: Page) => on.getByRole('link', { name: 'Synced' });
	await expect(synced(page)).toBeVisible();
	await silence(page);
	const other = await context.newPage();
	await other.goto('/account', { waitUntil: 'networkidle' });
	await signOutButton(other).click();
	await expect(signOutButton(other)).toHaveAttribute('aria-busy', 'true');
	const ask = other.getByRole('alertdialog', { name: 'Sign out?' });
	await expect(ask).toBeVisible({ timeout: 20_000 });
	await expect(other).toHaveURL('/account');
	// Nobody has said yet that all is sent.
	await expect(synced(other)).toHaveCount(0);
	await ask.getByRole('button', { name: 'Stay' }).click();
	await expect(signOutButton(other)).not.toHaveAttribute('aria-busy', 'true');
});

test('a sign-out before the store is open waits for it, and asks', async ({ page }) => {
	await signIn(page, person);
	await page.goto('/drafts');
	await page.getByRole('button', { name: 'Keep a draft' }).click();
	await expect(page.getByRole('status').getByRole('link', { name: '1 not sent' })).toBeVisible();
	let answer = () => {};
	const held = new Promise<void>((resolve) => (answer = resolve));
	await page.route('**/offline/identity', async (route) => {
		await held;
		await route.continue();
	});
	const asked = page.waitForRequest('**/offline/identity');
	await page.goto('/account');
	await asked;
	await page
		.getByRole('navigation', { name: 'Primary' })
		.getByRole('button', { name: 'Sign out' })
		.click();
	answer();
	const ask = page.getByRole('alertdialog', { name: 'Sign out with unsent changes?' });
	await expect(ask).toBeVisible();
	await expect(page).toHaveURL('/account');
});
