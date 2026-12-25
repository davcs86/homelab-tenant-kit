import { beforeEach, describe, expect, it } from 'vitest';
import { goto, invalidate, kit, page, preloadData, refreshAll } from './app/kit.svelte.js';

// The stand-in for SvelteKit's client keeps to what SvelteKit 3 does, as DrawerHost relies on it.
beforeEach(() => kit.reset());

describe('the answer of preloadData', () => {
	it('is given again for the same address, however old it is, until another address is asked', async () => {
		let time = 0;
		kit.preload = () => ({ type: 'loaded', status: 200, data: { time: ++time } });
		const first = await preloadData('/items/new?day=1');
		expect(await preloadData('/items/new?day=1#name')).toBe(first);
		expect(kit.preloads).toEqual(['/items/new?day=1']);
		await preloadData('/items/new?day=2');
		expect(await preloadData('/items/new?day=1')).toMatchObject({ data: { time: 3 } });
	});

	it('is asked anew for another spelling of the address, which the server does not get', async () => {
		for (const search of ['', '?&', '?&&', '?&', '?day=1', '?day=1&']) {
			await preloadData(`/items/new${search}`);
		}
		const [plain, withDay] = ['/items/new', '/items/new?day=1'];
		expect(kit.preloads).toEqual([plain, plain, plain, plain, withDay, withDay]);
	});

	it('stays when a sheet opens, and goes with a navigation, invalidate and refreshAll', async () => {
		await preloadData('/items/new');
		await goto('/items/new', { state: { drawer: {} }, shallow: true });
		await preloadData('/items/new');
		expect(kit.preloads).toHaveLength(1);
		history.back();
		await expect.poll(() => page.state).toEqual({});
		await preloadData('/items/new');
		expect(kit.preloads).toHaveLength(1);
		let asked = 1;
		for (const drop of [
			() => goto('/items'),
			() => kit.leave('/items'),
			() => invalidate(() => false),
			() => refreshAll()
		]) {
			await drop();
			await preloadData('/items/new');
			expect(kit.preloads, String(drop)).toHaveLength(++asked);
		}
	});

	it('is not kept when it failed', async () => {
		kit.preload = () => ({ type: 'error', status: 500, error: { message: 'Internal Error' } });
		await preloadData('/items/new');
		await preloadData('/items/new');
		expect(kit.preloads).toHaveLength(2);
	});
});

describe('invalidate', () => {
	it('loads nothing when nothing depends on it, and page.state stays', async () => {
		page.state = { drawer: 'open' };
		await invalidate(() => false);
		expect([kit.refreshes, page.state]).toEqual([0, { drawer: 'open' }]);
		page.state = {};
	});

	it('makes the load that refreshAll still has open, whose own call then ends without it', async () => {
		let come = () => {};
		kit.loading = new Promise((resolve) => (come = resolve));
		let loaded = 0;
		kit.loaded = () => loaded++;
		const refresh = refreshAll();
		const other = invalidate(() => false, true);
		expect(kit.refreshes).toBe(2);
		come();
		await Promise.all([refresh, other]);
		expect(loaded).toBe(1);
		await invalidate(() => false, true);
		expect(kit.refreshes).toBe(2);
	});

	it('also makes a load that a sheet stopped', async () => {
		kit.loading = new Promise((resolve) => setTimeout(resolve, 50));
		const refresh = refreshAll();
		await goto('/items/new', { state: { drawer: {} }, shallow: true });
		await refresh;
		await invalidate(() => false, true);
		expect(kit.refreshes).toBe(2);
		history.back();
		await expect.poll(() => page.state).toEqual({});
	});
});
