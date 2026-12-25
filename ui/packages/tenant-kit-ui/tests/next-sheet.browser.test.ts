import { page, userEvent } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Component } from 'svelte';
import type { ActionResult } from '$app/forms';
import { loadAgain, SENTENCES, toast } from '../src/lib/index.js';
import { kit, page as appPage, refreshAll } from './app/kit.svelte.js';
import LateAnswerHarness from './fixtures/LateAnswerHarness.svelte';
import OldEffectHarness from './fixtures/OldEffectHarness.svelte';
import OwnListHarness from './fixtures/OwnListHarness.svelte';
import { late } from './fixtures/late.svelte.js';
import { closeAnyDrawer, renderInMain } from './render.js';

const STORED: ActionResult = { type: 'redirect', status: 303, location: '/items' };
const home = appPage.url.href;
const soon = () => new Promise((resolve) => setTimeout(resolve, 100));
const sheet = (name: string) => page.getByRole('dialog', { name });

/** A tap on the page's link, which a sheet that still closes lies over. */
const tap = (name: string) =>
	(page.getByRole('link', { name, includeHidden: true }).element() as HTMLElement).click();

/** Holds each Back, whose popstate comes later than the call, until the returned function lets it go. */
function holdBack(): { backs: () => number; letGo: () => void } {
	const back = vi.spyOn(history, 'back').mockImplementation(() => {});
	return {
		backs: () => back.mock.calls.length,
		letGo: () => {
			back.mockRestore();
			history.back();
		}
	};
}

beforeEach(async () => {
	kit.reset();
	toast.dismiss();
	late.at = 'list';
	kit.result = STORED;
	vi.stubGlobal('fetch', async () => new Response('{"username":"sam"}', { status: 200 }));
});
const openIn = async (list: Component) => {
	await renderInMain(list, {});
	await page.getByRole('link', { name: 'Add item' }).click();
	await expect.element(sheet('Add item')).toBeVisible();
};
afterEach(async () => {
	vi.restoreAllMocks();
	await closeAnyDrawer();
	appPage.url.href = home;
	vi.unstubAllGlobals();
});

/** Who opens the sheet, and the name of its second link. */
const LISTS = [
	["the shell's sheet", LateAnswerHarness, 'Add user'],
	["a list's own sheet", OwnListHarness, 'Edit item'],
	["the shell's sheet, with the effect of kit 1.9.0", OldEffectHarness, 'Add user']
] as const;

describe('the next sheet, opened while the last one closes', () => {
	for (const [whose, list, next] of LISTS) {
		for (const [what, close] of [
			['a save', () => sheet('Add item').getByRole('button', { name: 'Add item' }).click()],
			['Escape', () => userEvent.keyboard('{Escape}')]
		] as const) {
			it(`${whose}, between Back and its popstate, after ${what}: it opens, and closes to the page`, async () => {
				await openIn(list);
				const { backs, letGo } = holdBack();
				await close();
				await vi.waitFor(() => expect(backs()).toBe(1));
				tap(next);
				await soon();
				letGo();
				await expect.element(sheet(next), { timeout: 3000 }).toBeVisible();
				await soon();
				await expect.element(sheet(next)).toBeVisible();
				await expect.element(sheet('Add item')).not.toBeInTheDocument();
				await userEvent.keyboard('{Escape}');
				await expect.element(sheet(next)).not.toBeInTheDocument();
				await soon();
				expect(page.getByRole('dialog').elements()).toEqual([]);
				await expect.element(page.getByRole('link', { name: next })).toHaveFocus();
			});
		}
	}

	it('as soon as the last one has gone: the message of the save does not wait for it', async () => {
		await openIn(LateAnswerHarness);
		const gone = new Promise<void>((resolve) =>
			addEventListener('popstate', () => (tap('Add user'), resolve()), { once: true })
		);
		await sheet('Add item').getByRole('button', { name: 'Add item' }).click();
		await gone;
		await expect.element(page.getByText('Item added'), { timeout: 1000 }).toBeVisible();
		await expect.element(sheet('Add user')).toBeVisible();
		await soon();
		await expect.element(sheet('Add user')).toBeVisible();
	});

	it('while the list loads after the save: it stays, and the list loads when it closes', async () => {
		await openIn(LateAnswerHarness);
		let arrive!: () => void;
		kit.loading = new Promise((resolve) => (arrive = resolve));
		kit.loaded = vi.fn();
		await sheet('Add item').getByRole('button', { name: 'Add item' }).click();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await page.getByRole('link', { name: 'Add user' }).click();
		await expect.element(sheet('Add user')).toBeVisible();
		arrive();
		await soon();
		await expect.element(sheet('Add user')).toBeVisible();
		expect(kit.loaded).not.toHaveBeenCalled();
		await userEvent.keyboard('{Escape}');
		await vi.waitFor(() => expect(kit.loaded).toHaveBeenCalledOnce());
	});
});

describe('a sheet tapped while the page loads again: it opens at once, and what was typed stays', () => {
	let arrive!: () => void;
	beforeEach(() => {
		late.at = 'own';
		late.stored = { name: 'Sam', kind: 'a', daily: false };
		kit.loading = new Promise((resolve) => (arrive = resolve));
		kit.loaded = () => (late.stored = { name: 'SAM', kind: 'b', daily: false });
	});
	/** Types into the page while its load runs, taps, closes the sheet, and lets the load come. */
	async function meet(tapped: string) {
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		// The form in the sheet has a Name too.
		const name = document.querySelector<HTMLInputElement>('main [name="name"]')!;
		await userEvent.fill(name, 'Samantha');
		await page.getByRole('link', { name: tapped }).click();
		await expect.element(sheet(tapped), { timeout: 1000 }).toBeVisible();
		expect(kit.refreshes).toBe(1);
		arrive();
		await soon();
		expect(name.value).toBe('Samantha');
		await userEvent.keyboard('{Escape}');
		// The load that the sheet stopped is made up for.
		await expect.element(page.getByLabelText('Kind')).toHaveValue('b');
		expect([name.value, kit.refreshes]).toEqual(['Samantha', 2]);
	}

	it('after a save in a sheet', async () => {
		await openIn(LateAnswerHarness);
		await sheet('Add item').getByRole('button', { name: 'Add item' }).click();
		await meet('Add item');
		expect(kit.preloads).toEqual(['/items/new', '/items/new']);
	});

	it('after a save in place', async () => {
		kit.result = { type: 'success', status: 200, location: '' };
		await renderInMain(LateAnswerHarness, {});
		await page.getByRole('button', { name: 'Save' }).click();
		await meet('Add user');
	});
});

describe("a load of the app's own that a sheet stopped", () => {
	for (const [what, close] of [
		[
			'a save in the sheet',
			() => sheet('Add item').getByRole('button', { name: 'Add item' }).click()
		],
		['Close', () => sheet('Add item').getByRole('button', { name: 'Close' }).click()],
		['Back', () => history.back()]
	] as const) {
		it(`does not run under the sheet, where it could fail, and comes after ${what}`, async () => {
			let arrive!: () => void;
			kit.loading = new Promise((resolve) => (arrive = resolve));
			kit.loaded = vi.fn();
			await renderInMain(LateAnswerHarness, {});
			const own = refreshAll();
			await page.getByRole('link', { name: 'Add item' }).click();
			await expect.element(sheet('Add item')).toBeVisible();
			arrive();
			await own;
			await soon();
			expect(kit.refreshes).toBe(1);
			await close();
			await expect.element(sheet('Add item')).not.toBeInTheDocument();
			await vi.waitFor(() => expect(kit.loaded).toHaveBeenCalled());
			await soon();
		});
	}

	for (const [what, before] of [
		[
			'waits for its data',
			async () => {
				vi.stubGlobal('fetch', async () => new Response('', { status: 503 }));
				loadAgain();
			}
		],
		['hangs after a save', () => page.getByRole('button', { name: 'Save' }).click()]
	] as const) {
		it(`comes also where the load of the page before ${what}`, async () => {
			let end!: () => void;
			let arrive!: () => void;
			late.at = 'own';
			kit.result = { type: 'success', status: 200, location: '' };
			kit.loading = new Promise((resolve) => (end = resolve));
			await renderInMain(LateAnswerHarness, {});
			await before();
			await soon();
			await kit.leave('/elsewhere');
			kit.loading = new Promise((resolve) => (arrive = resolve));
			kit.loaded = vi.fn();
			const own = refreshAll();
			await page.getByRole('link', { name: 'Add item' }).click();
			await expect.element(sheet('Add item')).toBeVisible();
			arrive();
			await own;
			await soon();
			expect(kit.loaded).not.toHaveBeenCalled();
			await userEvent.keyboard('{Escape}');
			await vi.waitFor(() => expect(kit.loaded).toHaveBeenCalledOnce());
			// Ends what the page before still asks.
			end();
			dispatchEvent(new Event('online'));
			await soon();
		});
	}
});

describe('Back and Forward between two sheets', () => {
	it('keep the refusal of the page under them, and what was typed after it', async () => {
		late.at = 'own';
		late.stored = { name: 'Sam', kind: 'a', daily: false };
		const data = { name: 'Sam!' };
		kit.result = { type: 'failure', status: 400, data, location: '' };
		await renderInMain(LateAnswerHarness, {});
		const [name, kind] = ['name', 'kind'].map((field) =>
			document.querySelector<HTMLInputElement>(`main [name="${field}"]`)!
		);
		await userEvent.fill(name, 'Sam!');
		await page.getByRole('button', { name: 'Save' }).click();
		await vi.waitFor(() => expect(appPage.form).toEqual(data));
		appPage.status = 400;
		await userEvent.fill(name, 'Sammy');
		await userEvent.selectOptions(kind, 'b');
		const stays = async () => {
			await soon();
			expect([appPage.form, appPage.status]).toEqual([data, 400]);
			expect([name.value, kind.value]).toEqual(['Sammy', 'b']);
		};
		for (const next of ['Add item', 'Add user']) {
			tap(next);
			await expect.element(sheet(next)).toBeVisible();
		}
		await stays();
		history.back();
		await expect.element(sheet('Add item')).toBeVisible();
		await stays();
		history.forward();
		await expect.element(sheet('Add user')).toBeVisible();
		await stays();
		history.back();
		await expect.element(sheet('Add item')).toBeVisible();
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet('Add item')).not.toBeInTheDocument();
		await stays();
	});
});

describe('a tap while a sheet still loads', () => {
	for (const [whose, list, next] of LISTS) {
		it(`${whose} opens again without the last refusal`, async () => {
			kit.result = {
				type: 'failure',
				status: 400,
				data: { message: 'Enter a name' },
				location: ''
			};
			await openIn(list as Component);
			await sheet('Add item').getByRole('button', { name: 'Add item' }).click();
			await expect.element(page.getByText('Answer: Enter a name')).toBeVisible();
			await userEvent.keyboard('{Escape}');
			await expect.element(sheet('Add item')).not.toBeInTheDocument();
			tap('Add item');
			await expect.element(sheet('Add item')).toBeVisible();
			await expect.element(page.getByText('Answer: Enter a name')).not.toBeInTheDocument();
		});

		it(`${whose}, closed without a save, opens again with the data of now`, async () => {
			let now = 0;
			kit.preload = () => ({ type: 'loaded', status: 200, data: { now: ++now } });
			await openIn(list as Component);
			for (const again of [2, 3]) {
				await userEvent.keyboard('{Escape}');
				await expect.element(sheet('Add item')).not.toBeInTheDocument();
				tap('Add item');
				await expect.element(sheet('Add item')).toBeVisible();
				expect(appPage.state.drawer).toMatchObject({ data: { now: again } });
			}
			expect([kit.preloads.length, kit.refreshes]).toEqual([3, 0]);
		});

		describe(`${whose}, while a load of the page is held`, () => {
			let arrive!: () => void;
			let answer!: () => void;
			// The effect of kit 1.9.0 still makes the held load once for each sheet, under it.
			const byEffect = list === OldEffectHarness ? 1 : 0;
			const hold = () => (kit.loading = new Promise((resolve) => (arrive = resolve)));
			// Ends both, so that no load is left for the next test.
			const end = async () => {
				arrive();
				answer();
				await soon();
			};
			beforeEach(() => (answer = () => {}));

			it("opens at once, though the load is the app's own, which comes once it closes", async () => {
				await renderInMain(list as Component, {});
				hold();
				kit.loaded = vi.fn();
				void refreshAll();
				tap('Add item');
				await soon();
				const open = sheet('Add item').elements().length;
				await end();
				expect([open, vi.mocked(kit.loaded).mock.calls.length]).toEqual([1, byEffect]);
				await expect.element(sheet('Add item')).toBeVisible();
				await userEvent.keyboard('{Escape}');
				await vi.waitFor(() => expect(kit.loaded).toHaveBeenCalledTimes(1));
			});

			it("leaves the app's own load to end also after a sheet that is closed meanwhile", async () => {
				await renderInMain(list as Component, {});
				hold();
				kit.loaded = vi.fn();
				void refreshAll();
				tap('Add item');
				await expect.element(sheet('Add item'), { timeout: 1000 }).toBeVisible();
				await userEvent.keyboard('{Escape}');
				await expect.element(sheet('Add item')).not.toBeInTheDocument();
				await end();
				expect(kit.loaded).toHaveBeenCalledTimes(1);
			});

			it('opens again with the data of now each time, after a save', async () => {
				let now = 0;
				kit.preload = () => ({ type: 'loaded', status: 200, data: { now: ++now } });
				await openIn(list as Component);
				hold();
				await sheet('Add item').getByRole('button', { name: 'Add item' }).click();
				await vi.waitFor(() => expect(kit.refreshes).toBe(1));
				const asked = new Promise<void>((resolve) => (answer = resolve));
				vi.stubGlobal('fetch', async () => {
					await asked;
					return new Response('{"username":"sam"}', { status: 200 });
				});
				const seen: unknown[] = [];
				for (let again = 0; again < 3; again++) {
					tap('Add item');
					await expect.element(sheet('Add item'), { timeout: 1000 }).toBeVisible();
					seen.push((appPage.state.drawer as { data: { now: number } }).data.now);
					await userEvent.keyboard('{Escape}');
					await expect.element(sheet('Add item')).not.toBeInTheDocument();
				}
				// No sheet has made that load.
				const loads = kit.refreshes;
				await end();
				expect([seen, loads]).toEqual([[2, 3, 4], 1 + 3 * byEffect]);
			});
		});

		/** Holds back every load, until those of a link's page are let go, once one is asked for. */
		async function holdLoads(): Promise<(name: string) => Promise<void>> {
			let held: { href: string; go: () => void }[] = [];
			kit.preload = (href) =>
				new Promise((resolve) => {
					const go = () => resolve({ type: 'loaded', status: 200, data: { href } });
					held.push({ href, go });
				});
			await renderInMain(list as Component, {});
			return async (name) => {
				const link = page
					.getByRole('link', { name, includeHidden: true })
					.element() as HTMLAnchorElement;
				const isIts = ({ href }: { href: string }) => href === link.pathname;
				await vi.waitFor(() => expect(held.some(isIts)).toBe(true));
				const its = held.filter(isIts);
				held = held.filter((load) => !isIts(load));
				for (const { go } of its) go();
			};
		}

		it(`${whose}: a second tap on its link opens nothing more, and one Back closes it`, async () => {
			const letGo = await holdLoads();
			tap('Add item');
			tap('Add item');
			await soon();
			tap('Add item');
			expect(kit.preloads).toHaveLength(1);
			const pushed = vi.spyOn(history, 'pushState');
			await letGo('Add item');
			await expect.element(sheet('Add item')).toBeVisible();
			await soon();
			expect(pushed).toHaveBeenCalledOnce();
			await userEvent.keyboard('{Escape}');
			await soon();
			expect(page.getByRole('dialog').elements()).toEqual([]);
			// The next tap is a new one.
			tap('Add item');
			await vi.waitFor(() => expect(kit.preloads).toHaveLength(2));
			await letGo('Add item');
			await expect.element(sheet('Add item')).toBeVisible();
		});

		it(`${whose}: taps until the sheet lies over its link open one`, async () => {
			await renderInMain(list as Component, {});
			const pushed = vi.spyOn(history, 'pushState');
			do {
				tap('Add item');
				await new Promise((resolve) => setTimeout(resolve));
			} while (page.getByRole('dialog').elements().length === 0);
			await soon();
			expect(pushed).toHaveBeenCalledOnce();
			await userEvent.keyboard('{Escape}');
			await soon();
			expect(page.getByRole('dialog').elements()).toEqual([]);
			await userEvent.keyboard('{Enter}');
			await expect.element(sheet('Add item')).toBeVisible();
		});

		it(`${whose}: two taps and a save, which closes it`, async () => {
			const letGo = await holdLoads();
			tap('Add item');
			tap('Add item');
			await letGo('Add item');
			await sheet('Add item').getByRole('button', { name: 'Add item' }).click();
			await expect.element(page.getByText('Item added')).toBeVisible();
			await soon();
			expect(page.getByRole('dialog').elements()).toEqual([]);
		});

		for (const [first, second] of [
			['Add item', next],
			[next, 'Add item']
		]) {
			it(`${whose}: a tap on another link wins, also when "${first}" loads first`, async () => {
				const letGo = await holdLoads();
				tap('Add item');
				tap(next);
				await vi.waitFor(() => expect(kit.preloads).toHaveLength(2));
				await letGo(first);
				await soon();
				await letGo(second);
				await expect.element(sheet(next)).toBeVisible();
				await soon();
				await expect.element(sheet(next)).toBeVisible();
				await userEvent.keyboard('{Escape}');
				await soon();
				expect(page.getByRole('dialog').elements()).toEqual([]);
			});
		}

		it(`${whose}: back to the first link while both load: it opens once`, async () => {
			const letGo = await holdLoads();
			for (const name of ['Add item', next, 'Add item']) tap(name);
			await vi.waitFor(() => expect(kit.preloads).toHaveLength(3));
			for (const name of ['Add item', next]) await letGo(name);
			await expect.element(sheet('Add item')).toBeVisible();
			await soon();
			await userEvent.keyboard('{Escape}');
			await soon();
			expect(page.getByRole('dialog').elements()).toEqual([]);
		});

		for (const [where, go] of [
			['another page', () => kit.leave('/elsewhere')],
			['the same page with another search', () => (appPage.url.search = '?q=b')]
		] as const) {
			it(`${whose}: does not open over ${where}, where its next tap is a new one`, async () => {
				const letGo = await holdLoads();
				tap('Add item');
				await go();
				await letGo('Add item');
				await soon();
				expect(page.getByRole('dialog').elements()).toEqual([]);
				tap('Add item');
				await letGo('Add item');
				await expect.element(sheet('Add item')).toBeVisible();
			});

			it(`${whose}: tapped again on ${where} while it still loads, it opens once`, async () => {
				const letGo = await holdLoads();
				tap('Add item');
				await vi.waitFor(() => expect(kit.preloads).toHaveLength(1));
				await go();
				tap('Add item');
				await vi.waitFor(() => expect(kit.preloads).toHaveLength(2));
				await letGo('Add item');
				await expect.element(sheet('Add item')).toBeVisible();
				await userEvent.keyboard('{Escape}');
				await soon();
				expect(page.getByRole('dialog').elements()).toEqual([]);
			});
		}

		/** The person's next page, whose load is held until the returned function lets it go. */
		function follow(pathname: string): () => Promise<void> {
			let arrive!: () => void;
			const left = kit.leave(pathname, () => {}, new Promise((resolve) => (arrive = resolve)));
			return async () => {
				arrive();
				await left;
				await soon();
			};
		}

		it(`${whose}: loaded before the page that was tapped after it, it lets that page come`, async () => {
			const letGo = await holdLoads();
			tap('Add item');
			const arrive = follow('/elsewhere');
			await letGo('Add item');
			await soon();
			expect(page.getByRole('dialog').elements()).toEqual([]);
			await arrive();
			expect(appPage.url.pathname).toBe('/elsewhere');
			expect(page.getByRole('dialog').elements()).toEqual([]);
		});

		it(`${whose}: opens once that link has led back to the same page`, async () => {
			const letGo = await holdLoads();
			tap('Add item');
			const arrive = follow(appPage.url.pathname);
			await letGo('Add item');
			await soon();
			expect(page.getByRole('dialog').elements()).toEqual([]);
			await arrive();
			await expect.element(sheet('Add item')).toBeVisible();
		});

		it(`${whose}: tapped after a link whose page still loads, it opens, and that page does not come`, async () => {
			const letGo = await holdLoads();
			const arrive = follow('/elsewhere');
			tap('Add item');
			await letGo('Add item');
			await expect.element(sheet('Add item')).toBeVisible();
			await arrive();
			await expect.element(sheet('Add item')).toBeVisible();
			expect(appPage.url.href).toBe(home);
		});

		it(`${whose}: opens when only the hash changed`, async () => {
			const letGo = await holdLoads();
			tap('Add item');
			appPage.url.hash = '#more';
			await letGo('Add item');
			await expect.element(sheet('Add item')).toBeVisible();
		});
	}

	it('a load that fails after a later tap on another link says nothing', async () => {
		let fail!: () => void;
		kit.preload = (href) =>
			href === '/items/new'
				? new Promise((resolve) => (fail = () => resolve({ type: 'error', status: 500 })))
				: { type: 'loaded', status: 200, data: { href } };
		await renderInMain(LateAnswerHarness, {});
		tap('Add item');
		tap('Add user');
		await expect.element(sheet('Add user')).toBeVisible();
		fail();
		await soon();
		expect(page.getByText(SENTENCES.serverError).elements()).toEqual([]);
	});
});
