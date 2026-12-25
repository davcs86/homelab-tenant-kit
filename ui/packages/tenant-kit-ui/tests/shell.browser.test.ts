import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { SvelteURL } from 'svelte/reactivity';
import { toast as sonner } from 'svelte-sonner';
import { navGroups, navIcons, navModel, toast, type NavEntry } from '../src/lib/index.js';
import type { OutboxStatus } from '../src/lib/offline/index.js';
import { kit, page as appPage } from './app/kit.svelte.js';
import { expectNoAxeViolations } from './axe.js';
import AppShellHarness from './fixtures/AppShellHarness.svelte';
import PageHeaderBackHarness from './fixtures/PageHeaderBackHarness.svelte';
import ShellBareHarness from './fixtures/ShellBareHarness.svelte';
import ShellGroupsHarness from './fixtures/ShellGroupsHarness.svelte';
import ShellHarness from './fixtures/ShellHarness.svelte';
import ShellStatusHarness from './fixtures/ShellStatusHarness.svelte';
import ToasterHarness from './fixtures/ToasterHarness.svelte';
import { renderInMain, settled } from './render.js';

const token = (name: string) =>
	getComputedStyle(document.documentElement).getPropertyValue(name).trim();
const style = (el: Element) => getComputedStyle(el);

const ENTRIES: NavEntry[] = [
	{ href: '/reports', label: 'Reports', primary: true },
	{ href: '/people', label: 'People', primary: true },
	{ href: '/places', label: 'Places', primary: true },
	{ href: '/plans', label: 'Plans', primary: true },
	{ href: '/account', label: 'Account' },
	{ href: '/account/tokens', label: 'Access tokens' }
];

const IDLE: OutboxStatus = {
	state: 'idle',
	waiting: 0,
	refused: 0,
	stuck: 0,
	persisted: true,
	reloadNeeded: false
};

/** Every label the navigation shows, in order: the entries, then the shell's own two. */
const ALL = [...ENTRIES.map((e) => e.label), 'Change theme', 'Sign out'];

function at(pathname: string): void {
	appPage.url = new SvelteURL(new URL(pathname, location.origin).href);
}

beforeEach(() => {
	kit.reset();
	at('/');
});
afterEach(async () => {
	toast.dismiss();
	if (appPage.state.drawer) {
		history.back();
		await vi.waitFor(() => expect(appPage.state.drawer).toBeUndefined());
	}
	await page.viewport(414, 896);
});

describe('navModel', () => {
	it('up to three primary entries become tabs; More holds the rest; the side nav holds every entry; Sign out is last', () => {
		const nav = navModel(ENTRIES, '/');
		expect(nav.tabs.map((e) => e.label)).toEqual(['Reports', 'People', 'Places']);
		expect(nav.more.map((e) => e.label)).toEqual([
			'Plans',
			'Account',
			'Access tokens',
			'Change theme',
			'Sign out'
		]);
		expect(nav.side.map((e) => e.label)).toEqual(ALL);
		expect(nav.more.at(-1)?.kind).toBe('signout');
		expect(nav.side.at(-1)?.kind).toBe('signout');
	});

	it('More is never the only tab: without a primary entry it is Users, or else the first entry', () => {
		const kitOnly = [
			{ href: '/account', label: 'Account' },
			{ href: '/account/tokens', label: 'Access tokens' },
			{ href: '/admin/users', label: 'Users' },
			{ href: '/admin/roles', label: 'Roles' }
		];
		const labels = (entries: NavEntry[]) => {
			const { tabs, more } = navModel(entries, '/');
			return [tabs, more].map((list) => list.map((e) => e.label));
		};
		expect(labels(kitOnly)).toEqual([
			['Users'],
			['Account', 'Access tokens', 'Roles', 'Change theme', 'Sign out']
		]);
		expect(labels(kitOnly.slice(0, 2))[0]).toEqual(['Account']);
		expect(labels([{ href: '/people', label: 'People' }, ...kitOnly.slice(0, 2)])[0]).toEqual([
			'People'
		]);
		expect(labels([])[0]).toEqual([]);
		// One primary entry is enough, the kit's own among them.
		expect(labels([{ href: '/', label: 'Home', primary: true }, ...kitOnly])[0]).toEqual(['Home']);
		expect(
			labels(kitOnly.map((e) => (e.label === 'Roles' ? { ...e, primary: true } : e)))[0]
		).toEqual(['Roles']);
	});

	it('a child route counts as its section, and only the closest section is current', () => {
		const current = (pathname: string) =>
			navModel(ENTRIES, pathname)
				.side.filter((e) => e.current)
				.map((e) => e.label);
		expect(current('/account/tokens/new')).toEqual(['Access tokens']);
		expect(current('/account/tokens')).toEqual(['Access tokens']);
		expect(current('/account')).toEqual(['Account']);
		expect(current('/reports/2026/q4')).toEqual(['Reports']);
		expect(current('/reportsx')).toEqual([]);
		// The home entry is current on the home page only.
		const home = navModel([{ href: '/', label: 'Home', primary: true }], '/reports');
		expect(home.side.filter((e) => e.current)).toEqual([]);
		expect(navModel([{ href: '/', label: 'Home' }], '/').side[0].current).toBe(true);
	});
});

// Kit v1.4.2: an entry's match lists more sections it is current in, `*` standing for exactly one path segment.
const KIDS: NavEntry[] = [
	{ href: '/', label: 'Today', primary: true },
	{ href: '/growth', label: 'Growth', primary: true, match: ['/kids/*/growth'] },
	{ href: '/timeline', label: 'Timeline', primary: true, match: ['/kids/*/timeline'] },
	{ href: '/kids', label: 'Kids' },
	{ href: '/account', label: 'Account' }
];

describe('navModel match', () => {
	const current = (entries: NavEntry[], pathname: string) =>
		navModel(entries, pathname)
			.side.filter((e) => e.current)
			.map((e) => e.label);

	it('an entry is current at or under its href, or at or under one of its patterns', () => {
		expect(current(KIDS, '/growth')).toEqual(['Growth']);
		expect(current(KIDS, '/kids/k-1/growth')).toEqual(['Growth']);
		expect(current(KIDS, '/kids/k-1/growth/2026-12')).toEqual(['Growth']);
		expect(current(KIDS, '/kids/k-2/timeline')).toEqual(['Timeline']);
		expect(current(KIDS, '/kids/k-1')).toEqual(['Kids']);
	});

	it('a pattern stops at segment boundaries: * is one whole segment, the rest literal', () => {
		for (const path of [
			'/kids/k-1/growthx',
			'/kids/k-1/b/growth',
			'/kids//growth',
			'/kids/growth',
			'/growthx'
		]) {
			expect(current(KIDS, path), path).not.toContain('Growth');
		}
		expect(current(KIDS, '/kids/k-1/growthx')).toEqual(['Kids']);
	});

	it('the closest match wins, as with hrefs: the longest matched path, then the earlier entry', () => {
		// /kids/k-1/growth: Kids matches 5 characters, Growth's pattern all 16.
		expect(current(KIDS, '/kids/k-1/growth')).toEqual(['Growth']);
		const tie: NavEntry[] = [
			{ href: '/a', label: 'First', match: ['/x/*'] },
			{ href: '/b', label: 'Second', match: ['/x/y'] }
		];
		expect(current(tie, '/x/y')).toEqual(['First']);
		expect(current(tie.toReversed(), '/x/y')).toEqual(['Second']);
		const nested: NavEntry[] = [
			{ href: '/x', label: 'Outer' },
			{ href: '/z', label: 'Inner', match: ['/x/*/deep'] }
		];
		expect(current(nested, '/x/1/deep/2')).toEqual(['Inner']);
		expect(current(nested, '/x/1/shallow')).toEqual(['Outer']);
	});

	it('entries without match behave exactly as before', () => {
		for (const path of [
			'/',
			'/reports/2026',
			'/account/tokens/new',
			'/reportsx',
			'/kids/k-1/growth'
		]) {
			expect(current(ENTRIES, path), path).toEqual(
				current(
					ENTRIES.map((e) => ({ ...e, match: [] })),
					path
				)
			);
		}
	});

	it('refuses a pattern that does not start with /, holds **, an empty segment or * inside a segment', () => {
		for (const bad of [
			'kids/*/growth',
			'/kids/**/growth',
			'/kids//growth',
			'/kids/',
			'/',
			'/kids/a*/growth'
		]) {
			expect(() => navModel([{ href: '/g', label: 'G', match: [bad] }], '/'), bad).toThrow(bad);
		}
	});
});

const GROUPED: NavEntry[] = [
	{ href: '/reports', label: 'Reports', primary: true, group: 'Decide' },
	{ href: '/people', label: 'People', group: 'Discover' },
	{ href: '/places', label: 'Places', primary: true, group: 'Discover' },
	{ href: '/plans', label: 'Plans', primary: true, group: 'Book' },
	{ href: '/ledger', label: 'Ledger', group: 'Book' },
	{ href: '/account', label: 'Account' }
];

describe('navigation groups (v1.8)', () => {
	it('navGroups: neighbours of one group are one run, entries without a group another, the two actions the last', () => {
		const runs = navGroups(navModel(GROUPED, '/').side);
		expect(runs.map((r) => [r.label, r.actions, r.items.map((i) => i.label)])).toEqual([
			['Decide', false, ['Reports']],
			['Discover', false, ['People', 'Places']],
			['Book', false, ['Plans', 'Ledger']],
			[undefined, false, ['Account']],
			[undefined, true, ['Change theme', 'Sign out']]
		]);
	});

	it('navModel: with a group the side nav keeps the entries own order; tabs and More are as without', () => {
		const nav = navModel(GROUPED, '/');
		expect(nav.side.map((e) => e.label)).toEqual([
			...GROUPED.map((e) => e.label),
			'Change theme',
			'Sign out'
		]);
		expect(nav.tabs.map((e) => e.label)).toEqual(['Reports', 'Places', 'Plans']);
		expect(nav.more.map((e) => e.label)).toEqual([
			'People',
			'Ledger',
			'Account',
			'Change theme',
			'Sign out'
		]);
	});

	const KIT: NavEntry[] = [
		{ href: '/account', label: 'Account' },
		{ href: '/account/tokens', label: 'Access tokens' },
		{ href: '/admin/users', label: 'Users' },
		{ href: '/admin/roles', label: 'Roles' }
	];
	const people = (e: NavEntry) => (e.href.startsWith('/admin/') ? { ...e, group: 'People' } : e);
	const usersTab = (e: NavEntry) => (e.href === '/admin/users' ? { ...e, primary: true } : e);
	const STOCK: NavEntry = { href: '/stock', label: 'Stock', primary: true, group: 'Stores' };

	it("with the kit's entries: each stands once, in the tabs or in More, and no group's name stands over nothing", () => {
		// The entries, their tabs, and the names of groups in More and at the side.
		const cases: [NavEntry[], string[], string[], string[]][] = [
			// The group's only entry is a tab, beside one of the kit's.
			[[STOCK, ...KIT.map(usersTab)], ['Stock', 'Users'], [], ['Stores']],
			[
				[STOCK, ...KIT.map(people).map(usersTab)],
				['Stock', 'Users'],
				['People'],
				['Stores', 'People']
			],
			// An administrator without pages of the app's.
			[KIT, ['Users'], [], []],
			[KIT.map(people), ['Users'], ['People'], ['People']],
			[KIT.map((e) => (e.label === 'Users' ? people(e) : e)), ['Users'], [], ['People']]
		];
		for (const [entries, tabs, inMore, atSide] of cases) {
			const nav = navModel(entries, '/admin/users');
			const labels = entries.map((e) => e.label);
			const name = JSON.stringify(entries);
			const links = (items: { kind: string; label: string }[]) =>
				items.filter((i) => i.kind === 'link').map((i) => i.label);
			expect(
				nav.tabs.map((e) => e.label),
				name
			).toEqual(tabs);
			expect([...tabs, ...links(nav.more)].toSorted(), name).toEqual(labels.toSorted());
			expect(links(nav.side).toSorted(), name).toEqual(labels.toSorted());
			expect(
				nav.side.filter((e) => e.current).map((e) => e.label),
				name
			).toEqual(['Users']);
			for (const [items, names] of [
				[nav.more, inMore],
				[nav.side, atSide]
			] as const) {
				const runs = navGroups(items);
				expect(
					runs.flatMap((r) => r.label ?? []),
					name
				).toEqual(names);
				expect(
					runs.every((r) => r.items.length > 0),
					name
				).toBe(true);
			}
		}
	});

	it("one of the kit's entries is a tab and its group's other entry is in More, each current on its own page", async () => {
		await page.viewport(390, 844);
		const entries = [STOCK, ...KIT.map(people).map(usersTab)];
		at('/admin/users');
		const first = await render(ShellGroupsHarness, { entries });
		const bar = () => first.getByRole('navigation', { name: 'Primary' });
		await expect
			.element(bar().getByRole('link', { name: 'Users' }))
			.toHaveAttribute('aria-current', 'page');
		await expect
			.element(bar().getByRole('button', { name: 'More' }))
			.not.toHaveAttribute('aria-current');
		at('/admin/roles');
		await expect
			.element(bar().getByRole('link', { name: 'Users' }))
			.not.toHaveAttribute('aria-current');
		const button = bar().getByRole('button', { name: 'More' });
		await expect.element(button).toHaveAttribute('aria-current', 'true');
		await button.click();
		const more = page.getByRole('dialog', { name: 'More' });
		const group = more.getByRole('list', { name: 'People' });
		await expect.element(group.getByRole('listitem')).toHaveTextContent('Roles');
		await expect
			.element(group.getByRole('link', { name: 'Roles' }))
			.toHaveAttribute('aria-current', 'page');
		expect(more.element().querySelectorAll('[data-nav-group]')).toHaveLength(1);
	});

	it('without a group on any entry the side nav and More are drawn as before: no heading, one More list', async () => {
		await page.viewport(980, 780);
		const screen = await render(ShellGroupsHarness, { entries: ENTRIES });
		const nav = screen.getByRole('navigation', { name: 'Primary' });
		await expect.element(nav).toBeVisible();
		expect(nav.element().querySelectorAll('[data-nav-group], [role=group]')).toHaveLength(0);
		expect(nav.element().querySelectorAll('hr')).toHaveLength(1);
	});

	/** The space over each name of a group and each row, by its text; the first has none. */
	function spaces(box: Element): Record<string, number> {
		const parts = [...box.querySelectorAll('[data-nav-group], [data-entry], li :is(a, button)')];
		return Object.fromEntries(
			parts.slice(1).map((el, i) => {
				const top = el.getBoundingClientRect().top;
				const pad = el.matches('[data-nav-group]') ? parseFloat(style(el).paddingTop) : 0;
				const label = (el.querySelector('[data-label]') ?? el).textContent!.trim();
				return [label, Math.round(top + pad - parts[i].getBoundingClientRect().bottom)];
			})
		);
	}

	it("an entry with no group stands as far from the group before it as a group's name; without a group nothing moves", async () => {
		const HOME: NavEntry = { href: '/', label: 'Home', primary: true };
		const [items, orders, ledger] = ['Items', 'Orders', 'Ledger'].map((label, i) => ({
			href: `/${label.toLowerCase()}`,
			label,
			group: i < 2 ? 'Stores' : 'Book'
		}));
		const side = async (entries: NavEntry[]) => {
			await page.viewport(1280, 800);
			const screen = await render(ShellGroupsHarness, { entries });
			const nav = screen.getByRole('navigation', { name: 'Primary' });
			await expect.element(nav).toBeVisible();
			const found = spaces(nav.element());
			await screen.unmount();
			return found;
		};
		const more = async (entries: NavEntry[]) => {
			await page.viewport(390, 844);
			const screen = await render(ShellGroupsHarness, { entries });
			await screen.getByRole('button', { name: 'More' }).click();
			const sheet = page.getByRole('dialog', { name: 'More' });
			await expect.element(sheet).toBeVisible();
			const found = spaces(sheet.element().querySelector('div:has(> ul)')!);
			await userEvent.keyboard('{Escape}');
			await expect.element(sheet).not.toBeInTheDocument();
			await screen.unmount();
			return found;
		};
		const grouped = [HOME, items, orders, ledger, ...KIT];
		const rows = { Orders: 4, Book: 14, Account: 14, 'Access tokens': 4, Users: 4, Roles: 4 };
		expect(await side(grouped)).toMatchObject({ Stores: 14, ...rows, 'Change theme': 21 });
		expect(await more(grouped)).toMatchObject({ ...rows, 'Change theme': 4, 'Sign out': 4 });
		// The shell's own two may be what follows the group.
		expect(await more([HOME, ledger])).toMatchObject({ 'Change theme': 14, 'Sign out': 4 });

		const plain = [HOME, ...KIT];
		expect(await side(plain)).toEqual({
			Account: 21,
			'Access tokens': 4,
			Users: 4,
			Roles: 4,
			'Change theme': 4,
			'Sign out': 4
		});
		expect(new Set(Object.values(await more(plain)))).toEqual(new Set([4]));
	});

	for (const [width, height] of [
		[980, 780],
		[1280, 800]
	]) {
		it(`at ${width} px: each group is named once, over its entries, and the shell's two actions stand under a hairline`, async () => {
			await page.viewport(width, height);
			at('/places/7');
			const screen = await render(ShellGroupsHarness, { entries: GROUPED });
			const nav = screen.getByRole('navigation', { name: 'Primary' });
			await expect.element(nav).toBeVisible();
			expect(nav.element().getBoundingClientRect().width).toBe(225);

			const groups = nav.getByRole('group');
			expect(
				groups
					.elements()
					.map((g) => [
						g.getAttribute('aria-labelledby') &&
							document.getElementById(g.getAttribute('aria-labelledby')!)?.textContent?.trim(),
						[...g.querySelectorAll('[data-entry]')].map((e) => e.textContent?.trim())
					])
			).toEqual([
				['Decide', ['Reports']],
				['Discover', ['People', 'Places']],
				['Book', ['Plans', 'Ledger']]
			]);
			await expect.element(nav.getByRole('group', { name: 'Discover' })).toBeVisible();

			const items = [...nav.element().querySelectorAll('a[data-entry], button[data-entry]')];
			expect(items.map((i) => i.textContent?.trim())).toEqual([
				...GROUPED.map((e) => e.label),
				'Change theme',
				'Sign out'
			]);
			for (const item of items) {
				expect(item.getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
			}
			await expect
				.element(nav.getByRole('link', { name: 'Places' }))
				.toHaveAttribute('aria-current', 'page');

			const probe = document.body.appendChild(document.createElement('span'));
			probe.style.color = 'var(--muted-foreground)';
			onTestFinished(() => probe.remove());
			for (const name of nav.element().querySelectorAll('[data-nav-group]')) {
				expect(style(name).fontSize).toBe('12.5px');
				expect(style(name).fontWeight).toBe('600');
				expect(style(name).color).toBe(style(probe).color);
			}
			// One hairline: over Change theme and Sign out.
			const rules = nav.element().querySelectorAll('hr');
			expect(rules).toHaveLength(1);
			expect(rules[0].nextElementSibling?.textContent?.trim()).toBe('Change theme');
			await expectNoAxeViolations();
		});
	}

	it('at 390 px: the tabs are the first three primary entries, and More names the groups of the rest', async () => {
		await page.viewport(390, 844);
		const screen = await render(ShellGroupsHarness, { entries: GROUPED });
		const navs = screen.getByRole('navigation', { name: 'Primary' });
		await expect.element(navs).toBeVisible();
		expect(
			[...navs.element().querySelectorAll('a, button')].map((t) => t.textContent?.trim())
		).toEqual(['Reports', 'Places', 'Plans', 'More']);

		await navs.getByRole('button', { name: 'More' }).click();
		const more = page.getByRole('dialog', { name: 'More' });
		await expect.element(more).toBeVisible();
		await settled(more.element());
		const lists = [...more.element().querySelectorAll('ul')];
		expect(
			lists.map((ul) => [
				ul.getAttribute('aria-labelledby') &&
					document.getElementById(ul.getAttribute('aria-labelledby')!)?.textContent?.trim(),
				[...ul.querySelectorAll('[data-label]')].map((l) => l.textContent)
			])
		).toEqual([
			['Discover', ['People']],
			['Book', ['Ledger']],
			[null, ['Account']],
			[null, ['Change theme', 'Sign out']]
		]);
		await expect.element(more.getByRole('list', { name: 'Discover' })).toBeVisible();
		for (const row of more.element().querySelectorAll('li a, li button')) {
			expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(56);
		}
		for (const name of more.element().querySelectorAll('[data-nav-group]')) {
			expect(parseFloat(style(name).fontSize)).toBeGreaterThanOrEqual(12);
		}
		await expectNoAxeViolations();
	});

	it('a group name of one long word breaks inside the side nav, also at 200 % text', async () => {
		await page.viewport(980, 780);
		document.documentElement.style.fontSize = '200%';
		onTestFinished(() => {
			document.documentElement.style.removeProperty('font-size');
		});
		const long = 'Pneumonoultramicroscopicsilicovolcanoconiosis';
		const screen = await render(ShellGroupsHarness, {
			entries: [{ href: '/reports', label: 'Reports', group: long }]
		});
		const nav = screen.getByRole('navigation', { name: 'Primary' }).element();
		expect(nav.scrollWidth).toBeLessThanOrEqual(nav.clientWidth);
		expect(document.scrollingElement!.scrollWidth).toBeLessThanOrEqual(innerWidth);
	});
});

describe('AppShell with entries', () => {
	it('at 390 px: one Primary navigation, a tab bar of at most four items, and a More sheet with the rest', async () => {
		await page.viewport(390, 844);
		const screen = await render(ShellHarness, { entries: ENTRIES });
		const navs = screen.getByRole('navigation', { name: 'Primary' });
		await expect.element(navs).toBeVisible();
		expect(navs.elements()).toHaveLength(1);
		const tabs = navs.element().querySelectorAll('a, button');
		expect([...tabs].map((t) => t.textContent?.trim())).toEqual([
			'Reports',
			'People',
			'Places',
			'More'
		]);
		for (const tab of tabs) {
			expect(tab.getBoundingClientRect().height, tab.textContent!).toBeGreaterThanOrEqual(52);
			expect(style(tab).fontSize).toBe('12px');
		}
		await expectNoAxeViolations();

		await navs.getByRole('button', { name: 'More' }).click();
		const more = page.getByRole('dialog', { name: 'More' });
		await expect.element(more).toBeVisible();
		// Measured mid-slide, a row's edges sit at a fractional y and lose a 2^-14 to float rounding: let it settle.
		await Promise.all(
			more
				.element()
				.getAnimations({ subtree: true })
				.map((a) => a.finished)
		);
		const rows = more.element().querySelectorAll('li a, li button');
		expect([...rows].map((r) => r.querySelector('[data-label]')?.textContent)).toEqual([
			'Plans',
			'Account',
			'Access tokens',
			'Change theme',
			'Sign out'
		]);
		for (const row of rows) {
			expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(56);
		}
		await expectNoAxeViolations();
	});

	for (const [width, height] of [
		[980, 780],
		[1280, 800]
	]) {
		it(`at ${width} px: a side nav with every entry, Sign out last, and no More`, async () => {
			await page.viewport(width, height);
			const screen = await render(ShellHarness, { entries: ENTRIES });
			const nav = screen.getByRole('navigation', { name: 'Primary' });
			await expect.element(nav).toBeVisible();
			expect(nav.elements()).toHaveLength(1);
			expect(nav.element().getBoundingClientRect().width).toBe(225);
			const items = [...nav.element().querySelectorAll('a[data-entry], button[data-entry]')];
			expect(items.map((i) => i.textContent?.trim())).toEqual(ALL);
			for (const item of items) {
				expect(item.getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
			}
			await expect.element(screen.getByRole('button', { name: 'More' })).not.toBeInTheDocument();
			await expectNoAxeViolations();
		});
	}

	it('marks the current section for a child route', async () => {
		await page.viewport(1280, 800);
		at('/account/tokens/new');
		const screen = await render(ShellHarness, { entries: ENTRIES });
		const nav = screen.getByRole('navigation', { name: 'Primary' });
		await expect
			.element(nav.getByRole('link', { name: 'Access tokens' }))
			.toHaveAttribute('aria-current', 'page');
		await expect
			.element(nav.getByRole('link', { name: 'Account' }))
			.not.toHaveAttribute('aria-current');
	});

	// KIT-04: the look of a chosen row, whose border is seen where the fill is not (--accent on --card is 1.09:1).
	it('the current entry has the accent fill and a primary border, in the side nav and in More', async () => {
		const looks = (link: Element) => {
			const s = style(link);
			return [s.backgroundColor, s.borderTopWidth, s.borderTopColor];
		};
		at('/account');
		await page.viewport(1280, 800);
		const wide = await render(ShellHarness, { entries: ENTRIES });
		const side = wide.getByRole('navigation', { name: 'Primary' });
		const current = side.getByRole('link', { name: 'Account' }).element();
		const other = side.getByRole('link', { name: 'Plans' }).element();
		expect(looks(current)).toEqual([token('--accent'), '1px', token('--primary')]);
		expect(looks(other).slice(0, 2)).toEqual(['rgba(0, 0, 0, 0)', '0px']);
		// The border moves neither the label nor the row.
		const label = (link: Element) => {
			const range = document.createRange();
			range.selectNodeContents(link.lastChild!);
			return range.getBoundingClientRect().left;
		};
		expect(label(current)).toBe(label(other));
		expect(current.getBoundingClientRect().height).toBe(other.getBoundingClientRect().height);
		// Hover is the fill alone.
		await userEvent.hover(other);
		expect(looks(other).slice(0, 2)).toEqual([token('--accent'), '0px']);
		await wide.unmount();

		await page.viewport(390, 844);
		const phone = await render(ShellHarness, { entries: ENTRIES });
		await phone.getByRole('button', { name: 'More' }).click();
		const more = page.getByRole('dialog', { name: 'More' });
		await expect.element(more).toBeVisible();
		expect(looks(more.getByRole('link', { name: 'Account' }).element())).toEqual([
			token('--accent'),
			'1px',
			token('--primary')
		]);
		expect(looks(more.getByRole('link', { name: 'Plans' }).element())[1]).toBe('0px');
		await expectNoAxeViolations();
	});

	it('no word of a More row breaks at 200 % text; its note goes under the label where it does not fit beside it', async () => {
		await page.viewport(360, 800);
		const entries: NavEntry[] = [...ENTRIES, { href: '/notices', label: 'Notifications' }];
		const screen = await render(ShellHarness, { entries });
		await screen.getByRole('button', { name: 'More' }).click();
		const more = page.getByRole('dialog', { name: 'More' }).element() as HTMLElement;
		await settled(more);
		const labels = () => [...more.querySelectorAll<HTMLElement>('li [data-label]')];
		const broken = () =>
			labels().flatMap((label) => {
				const text = label.firstChild as Text;
				return [...text.data.matchAll(/\S+/g)].flatMap(({ 0: word, index }) => {
					const range = document.createRange();
					range.setStart(text, index);
					range.setEnd(text, index + word.length);
					return new Set([...range.getClientRects()].map((r) => r.top)).size > 1 ? [word] : [];
				});
			});
		const under = (name: string) => {
			const label = labels().find((l) => l.textContent === name)!;
			const note = label.nextElementSibling!.getBoundingClientRect();
			return note.top >= label.getBoundingClientRect().bottom;
		};
		const root = document.documentElement;
		try {
			// At 360 px "Auto" fits beside the longest word of "Change theme"; at 320 px it does not.
			for (const [width, text, below] of [
				[320, '', false],
				[360, '200%', false],
				[320, '200%', true]
			] as const) {
				await page.viewport(width, 800);
				root.style.fontSize = text;
				const at = `${width} px, text ${text || '100%'}`;
				expect(broken(), at).toEqual([]);
				expect(under('Change theme'), at).toBe(below);
				expect(more.scrollWidth, at).toBe(more.clientWidth);
			}
		} finally {
			root.style.fontSize = '';
		}
	});

	it('a double tap on More does not tap the row that comes up under it', async () => {
		await page.viewport(390, 844);
		const phone = await render(ShellHarness, { entries: ENTRIES });
		const button = phone.getByRole('button', { name: 'More' });
		const { left, top } = button.element().getBoundingClientRect();
		const tap = (target: Element) =>
			target.dispatchEvent(
				new MouseEvent('click', {
					bubbles: true,
					cancelable: true,
					detail: 1,
					clientX: left + 9,
					clientY: top + 9
				})
			);
		tap(button.element());
		const more = page.getByRole('dialog', { name: 'More' });
		await expect.element(more).toBeVisible();
		const row = more.getByRole('button', { name: /^Change theme/ });
		tap(row.element());
		await new Promise((r) => setTimeout(r, 600));
		await expect.element(more).toBeVisible();
		tap(row.element());
		await expect.element(page.getByRole('dialog', { name: 'Change theme' })).toBeVisible();
	});

	// KIT-31: colour is not the only signal, and a page of the More sheet marks More.
	it('the icon of the current tab sits in a pill, and More has it when the page is in its sheet', async () => {
		await page.viewport(390, 844);
		const pill = (tab: Element) => {
			const box = tab.querySelector('[data-tab-icon]')!;
			const s = style(box);
			const { width, height } = box.getBoundingClientRect();
			return [s.borderTopWidth, s.borderTopColor, s.backgroundColor, width, height];
		};
		const marked = ['1px', token('--primary'), token('--accent'), 56, 28];
		at('/reports/2026');
		const reports = await render(ShellHarness, { entries: ENTRIES });
		const bar = reports.getByRole('navigation', { name: 'Primary' });
		const tab = bar.getByRole('link', { name: 'Reports' });
		const more = bar.getByRole('button', { name: 'More', exact: true });
		expect(pill(tab.element())).toEqual(marked);
		expect(pill(bar.getByRole('link', { name: 'People' }).element())[0]).toBe('0px');
		expect(pill(more.element())[0]).toBe('0px');
		await expect.element(more).not.toHaveAttribute('aria-current');
		expect(tab.element().getBoundingClientRect().height).toBe(52);
		await reports.unmount();

		at('/account/tokens');
		const tokens = await render(ShellHarness, { entries: ENTRIES });
		const moreHere = tokens
			.getByRole('navigation', { name: 'Primary' })
			.getByRole('button', { name: 'More', exact: true });
		await expect.element(moreHere).toHaveAttribute('aria-current', 'true');
		expect(pill(moreHere.element())).toEqual(marked);
		expect(style(moreHere.element()).color).toBe(token('--primary'));
		await expectNoAxeViolations();
	});

	// KIT-05: no hole in the column of icons.
	it('an entry without an icon gets a dot, in the side nav, in More and in the tabs', async () => {
		const entries: NavEntry[] = [
			{ href: '/reports', label: 'Reports', primary: true },
			{ href: '/', label: 'Home', primary: true, icon: navIcons.home },
			{ href: '/plans', label: 'Plans' },
			{ href: '/account', label: 'Account', icon: navIcons.account }
		];
		const mark = (item: Element) =>
			item.querySelector('svg') ? 'icon' : item.querySelector('[data-nav-dot]') ? 'dot' : 'hole';
		const marks = (items: Iterable<Element>) =>
			Object.fromEntries([...items].map((i) => [i.textContent!.trim(), mark(i)]));
		await page.viewport(1280, 800);
		const wide = await render(ShellHarness, { entries });
		const side = wide.getByRole('navigation', { name: 'Primary' }).element();
		expect(marks(side.querySelectorAll('[data-entry]'))).toEqual({
			Reports: 'dot',
			Home: 'icon',
			Plans: 'dot',
			Account: 'icon',
			'Change theme': 'icon',
			'Sign out': 'icon'
		});
		const dot = side.querySelector('[data-nav-dot]')!;
		expect(dot.closest('[aria-hidden="true"]')).not.toBeNull();
		expect(dot.getBoundingClientRect().width).toBe(6);
		await wide.unmount();

		await page.viewport(390, 844);
		const phone = await render(ShellHarness, { entries });
		const bar = phone.getByRole('navigation', { name: 'Primary' });
		expect(marks(bar.element().querySelectorAll('a, button'))).toEqual({
			Reports: 'dot',
			Home: 'icon',
			More: 'icon'
		});
		await bar.getByRole('button', { name: 'More' }).click();
		const more = page.getByRole('dialog', { name: 'More' });
		await expect.element(more).toBeVisible();
		expect(marks(more.element().querySelectorAll('li a'))).toEqual({
			Plans: 'dot',
			Account: 'icon'
		});
	});

	it("an entry's match marks it current in the tab bar and the side nav", async () => {
		at('/kids/k-1/growth');
		await page.viewport(390, 844);
		const phone = await render(ShellHarness, { entries: KIDS });
		const tabs = phone.getByRole('navigation', { name: 'Primary' });
		await expect
			.element(tabs.getByRole('link', { name: 'Growth' }))
			.toHaveAttribute('aria-current', 'page');
		await expect
			.element(tabs.getByRole('link', { name: 'Timeline' }))
			.not.toHaveAttribute('aria-current');
		await expect
			.element(tabs.getByRole('link', { name: 'Today' }))
			.not.toHaveAttribute('aria-current');
		phone.unmount();

		await page.viewport(1280, 800);
		const wide = await render(ShellHarness, { entries: KIDS });
		const side = wide.getByRole('navigation', { name: 'Primary' });
		await expect
			.element(side.getByRole('link', { name: 'Growth' }))
			.toHaveAttribute('aria-current', 'page');
		await expect
			.element(side.getByRole('link', { name: 'Kids' }))
			.not.toHaveAttribute('aria-current');
	});

	it('Sign out posts the sign-out form, or calls onSignOut', async () => {
		await page.viewport(1280, 800);
		const onSignOut = vi.fn();
		const screen = await render(ShellHarness, { entries: ENTRIES, onSignOut });
		const button = screen.getByRole('button', { name: 'Sign out' });
		const form = button.element().closest('form')!;
		expect(form.method).toBe('post');
		expect(new URL(form.action).pathname).toBe('/logout');
		await button.click();
		expect(onSignOut).toHaveBeenCalledOnce();
	});

	it('Sign out is busy until what onSignOut returned has settled, and one tap is enough', async () => {
		let settle!: () => void;
		const onSignOut = vi.fn(() => new Promise<void>((resolve) => (settle = resolve)));
		await page.viewport(1280, 800);
		const screen = await render(ShellHarness, { entries: ENTRIES, onSignOut });
		// More's has its note in the name.
		const button = screen.getByRole('button', { name: /^Sign out/ });
		const press = () => (button.element() as HTMLElement).click();
		const isBusy = async () => {
			await expect.element(button).toHaveAttribute('aria-busy', 'true');
			await expect.element(button).toHaveAttribute('aria-disabled', 'true');
			expect(getComputedStyle(button.element()).opacity).toBe('0.5');
		};
		await button.click();
		await isBusy();
		await expect.element(button).toHaveFocus();
		press();
		expect(onSignOut).toHaveBeenCalledOnce();

		// The phone's More has the same one.
		await page.viewport(390, 844);
		await screen.getByRole('button', { name: 'More' }).click();
		await isBusy();
		press();
		expect(onSignOut).toHaveBeenCalledOnce();
		settle();
		await expect.element(button).not.toHaveAttribute('aria-busy', 'true');
		await expect.element(button).not.toHaveAttribute('aria-disabled', 'true');
		press();
		expect(onSignOut).toHaveBeenCalledTimes(2);
	});

	it('Change theme opens the theme sheet', async () => {
		await page.viewport(1280, 800);
		const screen = await render(ShellHarness, { entries: ENTRIES });
		await screen.getByRole('button', { name: 'Change theme' }).click();
		await expect.element(page.getByRole('dialog', { name: 'Change theme' })).toBeVisible();
		await userEvent.keyboard('{Escape}');
		await expect.element(page.getByRole('dialog')).not.toBeInTheDocument();
	});

	it('hosts the drawer: a data-drawer link opens its page in a sheet', async () => {
		await page.viewport(1280, 800);
		const screen = await render(ShellHarness, { entries: ENTRIES });
		await screen.getByRole('link', { name: 'Add user' }).click();
		await expect.element(page.getByRole('dialog', { name: 'Add user' })).toBeVisible();
	});

	it('the header row is 48 px and the skip link moves to the content', async () => {
		await page.viewport(390, 844);
		const screen = await render(ShellHarness, { entries: ENTRIES });
		const header = screen.container.querySelector('[data-slot="app-shell-header"]')!;
		expect(header.getBoundingClientRect().height).toBeGreaterThanOrEqual(48);
		await userEvent.tab();
		const skip = screen.getByRole('link', { name: 'Skip to content' });
		await expect.element(skip).toHaveFocus();
		await expect.element(skip).toHaveAttribute('href', '#main');
	});

	it('from 768 px the header row is drawn only with something in it (KIT-14)', async () => {
		await page.viewport(1024, 768);
		const screen = await render(ShellHarness, { entries: ENTRIES });
		const row = () => screen.container.querySelector('[data-slot="app-shell-header"]')!;
		expect(style(row()).display).toBe('none');
		await screen.unmount();
		const status = await render(ShellStatusHarness, {
			appName: 'trackstand',
			entries: ENTRIES,
			status: IDLE
		});
		const synced = status.getByRole('link', { name: 'Synced', exact: true });
		await expect.element(synced).toBeVisible();
		// The page's own first line, an action at its end included, stands clear of the status (KIT-53).
		const title = status.getByRole('heading', { name: 'Page body' }).element();
		const gap = title.getBoundingClientRect().top - synced.element().getBoundingClientRect().bottom;
		expect(gap).toBeGreaterThanOrEqual(18);
	});

	// Kit v1.5.4: a tenant named "trackstand" with ui.offline scrolled sideways at 390 px and 200 % text.
	for (const [name, over, word] of [
		['in sync', {}, 'Synced'],
		['offline with changes waiting', { state: 'offline', waiting: 12 }, 'Offline · 12 waiting']
	] as const) {
		it(`at 390 px and 200 % text the header row wraps rather than scroll sideways (${name})`, async () => {
			await page.viewport(390, 844);
			const root = document.documentElement;
			try {
				root.style.fontSize = '200%';
				const screen = await render(ShellStatusHarness, {
					appName: 'trackstand',
					entries: ENTRIES,
					status: { ...IDLE, ...over }
				});
				await expect.element(screen.getByRole('link', { name: word, exact: true })).toBeVisible();
				const header = screen.container.querySelector('[data-slot="app-shell-header"]')!;
				const main = header.closest('main')!;
				for (const el of header.querySelectorAll('a')) {
					expect(el.getBoundingClientRect().right, el.textContent!).toBeLessThanOrEqual(
						main.getBoundingClientRect().right
					);
				}
				expect(header.scrollWidth).toBe(header.clientWidth);
				expect(main.scrollWidth).toBe(main.clientWidth);
				expect(document.scrollingElement!.scrollWidth).toBeLessThanOrEqual(window.innerWidth);
			} finally {
				root.style.fontSize = '';
			}
		});
	}

	// The primary entries of three tenants. The window's share limits a name only below 390 px, and only at large text.
	for (const names of [
		['Overview', 'Messages'],
		['Home', 'Timeline', 'Insights'],
		['Home', 'Timeline', 'Growth']
	]) {
		it(`the tabs ${names.join(', ')} and More: whole names, 4 px apart or more, from 320 px and at 200 % text`, async () => {
			const root = document.documentElement;
			try {
				const screen = await render(ShellHarness, {
					entries: names.map((label) => ({ href: `/${label}`, label, primary: true }))
				});
				const nav = screen.getByRole('navigation', { name: 'Primary' }).element();
				await document.fonts.ready;
				for (const width of [320, 340, 360, 375, 390, 430, 767]) {
					await page.viewport(width, 640);
					for (const size of [100, 200]) {
						root.style.fontSize = `${size}%`;
						const at = `${width} px, ${size} %`;
						const tabs = [...nav.querySelectorAll('a, button')].map((tab) => {
							const range = document.createRange();
							range.selectNodeContents(tab.lastChild!);
							const pill = tab.querySelector('[data-tab-icon]')!.getBoundingClientRect();
							return {
								box: tab.getBoundingClientRect(),
								name: range.getBoundingClientRect(),
								text: `${range}`.trim(),
								fontSize: style(tab).fontSize,
								pill: pill.width
							};
						});
						expect(tabs.map((t) => t.text)).toEqual([...names, 'More']);
						expect(nav.scrollWidth, at).toBe(nav.clientWidth);
						for (const [i, tab] of tabs.entries()) {
							const what = `${tab.text}, ${at}`;
							expect(tab.name.left, what).toBeGreaterThanOrEqual(tab.box.left);
							expect(tab.name.right, what).toBeLessThanOrEqual(tab.box.right);
							expect(tab.pill, what).toBeLessThanOrEqual(tab.box.width);
							if (i > 0)
								expect(tab.name.left - tabs[i - 1].name.right, what).toBeGreaterThanOrEqual(4);
							if (size === 100) {
								expect(tab.fontSize, what).toBe('12px');
								expect(tab.pill, what).toBe(56);
								expect(tab.box.width, what).toBeCloseTo(tabs[0].box.width, 1);
							} else if (width >= 390) expect(tab.fontSize, what).toBe('24px');
						}
					}
				}
			} finally {
				root.style.fontSize = '';
			}
		});
	}

	it('a name or a label of one long word breaks inside the side nav and the More sheet, also at 200 % text', async () => {
		const word = 'Benachrichtigungseinstellungen';
		const root = document.documentElement;
		const fits = (nav: Element) => {
			for (const size of ['', '200%']) {
				root.style.fontSize = size;
				expect(nav.scrollWidth, size).toBe(nav.clientWidth);
				const { right } = nav.getBoundingClientRect();
				for (const el of nav.querySelectorAll('a, button, a *'))
					expect(el.getBoundingClientRect().right, el.textContent!).toBeLessThanOrEqual(right);
			}
			root.style.fontSize = '';
		};
		try {
			await page.viewport(768, 800);
			const screen = await render(ShellStatusHarness, {
				appName: word,
				entries: [...ENTRIES, { href: '/notifications', label: word }],
				status: IDLE
			});
			const side = screen.getByRole('navigation', { name: 'Primary' });
			await expect.element(side.getByRole('link', { name: word }).last()).toBeVisible();
			fits(side.element());
			await page.viewport(320, 640);
			await screen.getByRole('button', { name: 'More' }).click();
			const more = screen.getByRole('dialog', { name: 'More' });
			await expect.element(more.getByRole('link', { name: word })).toBeVisible();
			await settled(more.element());
			fits(more.element());
		} finally {
			root.style.fontSize = '';
		}
	});
});

describe('the side nav in a low window', () => {
	it('scrolls, and no entry runs into the next one, also at 200 % text', async () => {
		await page.viewport(1280, 400);
		document.documentElement.style.fontSize = '200%';
		try {
			const label = 'Reports of every place and of every plan that is there';
			const more = [1, 2, 3].map((n) => ({ href: `/r${n}`, label: `${label} ${n}` }));
			const screen = await render(ShellHarness, { entries: [...ENTRIES, ...more] });
			const nav = screen.getByRole('navigation', { name: 'Primary' }).element();
			const entries = [...nav.querySelectorAll('[data-entry]')];
			let above = 0;
			for (const entry of entries) {
				const { top, bottom } = entry.getBoundingClientRect();
				expect(top, entry.textContent!).toBeGreaterThanOrEqual(above);
				expect(
					entry.querySelector(':scope > span:last-child')!.getBoundingClientRect().height
				).toBeLessThanOrEqual(bottom - top);
				above = bottom;
			}
		} finally {
			document.documentElement.style.fontSize = '';
		}
	});
});

describe('AppShell bare (KIT-58)', () => {
	for (const [width, height] of [
		[844, 390],
		[390, 844]
	]) {
		it(`at ${width} by ${height} px the frame is gone and back without mounting the page again`, async () => {
			await page.viewport(width, height);
			const screen = await render(ShellBareHarness, { entries: ENTRIES });
			const lap = screen.getByRole('textbox', { name: 'Lap' });
			await lap.fill('12');
			const input = lap.element();
			const primary = screen.getByRole('navigation', { name: 'Primary' });
			await expect.element(primary).toBeVisible();
			await expect.element(screen.getByText('Online')).toBeVisible();

			await screen.rerender({ bare: true });
			await expect.element(primary).not.toBeInTheDocument();
			await expect.element(screen.getByText('Online')).not.toBeInTheDocument();
			expect(lap.element()).toBe(input);
			await expect.element(lap).toHaveValue('12');
			await expect.element(lap).toHaveFocus();
			const main = screen.getByRole('main').element();
			expect(main.getBoundingClientRect().left).toBe(0);
			// No room kept for a tab bar that is not there.
			expect(style(main).paddingBottom).toBe('16px');
			// What stays: the skip link, the toaster and the sheets.
			await expect
				.element(screen.getByRole('link', { name: 'Skip to content' }))
				.toBeInTheDocument();
			toast('Saved');
			const saved = page.getByRole('listitem').filter({ hasText: 'Saved' });
			// It fades in: its contrast counts once it is there.
			await expect.poll(() => style(saved.element()).opacity).toBe('1');
			await expectNoAxeViolations();

			await screen.rerender({ bare: false });
			await expect.element(primary).toBeVisible();
			expect(lap.element()).toBe(input);
		});
	}
});

describe('AppShell with the v1.1 props alone', () => {
	it("renders v1.1's header: the Main navigation and the user menu, no Primary navigation", async () => {
		const screen = await render(AppShellHarness, { user: { username: 'test-user' } });
		await expect.element(screen.getByRole('navigation', { name: 'Main' })).toBeVisible();
		await expect
			.element(screen.getByRole('button', { name: 'Account menu for test-user' }))
			.toBeVisible();
		await expect
			.element(screen.getByRole('navigation', { name: 'Primary' }))
			.not.toBeInTheDocument();
	});
});

describe('PageHeader', () => {
	it('h1 30/600, a back link whose "‹" is decorative, and the hairline of an account page', async () => {
		const screen = await renderInMain(PageHeaderBackHarness, {});
		const h1 = screen.getByRole('heading', { level: 1, name: 'Access tokens' }).element();
		expect(style(h1).fontSize).toBe('30px');
		expect(style(h1).fontWeight).toBe('600');
		const back = screen.getByRole('link', { name: 'Account', exact: true });
		await expect.element(back).toHaveAttribute('href', '/account');
		expect(back.element().querySelector('[aria-hidden="true"]')?.textContent).toBe('‹');
		expect(back.element().getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
		const header = screen.container.querySelector('[data-slot="page-header"]')!;
		expect(style(header).borderBottomWidth).toBe('1px');
		expect(style(header).borderBottomColor).toBe(token('--border'));
		await expectNoAxeViolations('component');
	});
});

describe('Toaster', () => {
	afterEach(() => {
		vi.unstubAllGlobals();
		vi.useRealTimers();
	});

	it('bottom-centre, 84 px up, on the inverted surface; an action is the toast button', async () => {
		await page.viewport(390, 844);
		await render(ToasterHarness);
		toast('Saved', { action: { label: 'Undo', onClick: () => {} } });
		const item = page.getByRole('listitem').filter({ hasText: 'Saved' });
		await expect.element(item).toBeVisible();
		await vi.waitFor(() =>
			expect(innerHeight - item.element().getBoundingClientRect().bottom).toBe(84)
		);
		expect(style(item.element()).backgroundColor).toBe(token('--foreground'));
		expect(style(item.element()).color).toBe(token('--background'));
		const undo = item.getByRole('button', { name: 'Undo' }).element();
		expect(style(undo).color).toBe(token('--toast-link'));
		expect(undo.getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
		await expectNoAxeViolations('component');
	});

	it('is at least 48 px high, with an action or without (KIT-40)', async () => {
		await render(ToasterHarness);
		toast('Saved');
		const item = page.getByRole('listitem').filter({ hasText: 'Saved' });
		await expect.element(item).toBeVisible();
		await vi.waitFor(() => expect(item.element().getBoundingClientRect().height).toBe(48));
		toast.failure('It did not work.');
		const failed = page.getByRole('listitem').filter({ hasText: 'It did not work.' });
		await vi.waitFor(() => expect(failed.element().getBoundingClientRect().height).toBe(48));
	});

	describe('at 200 % text on a phone', () => {
		const LONG = 'The configuration of the second device was restored to what it was yesterday';
		const undo = { action: { label: 'Undo', onClick: () => {} } };
		const close = { cancel: { label: 'Close', onClick: () => {} } };
		const box = (el: Element) => el.getBoundingClientRect();
		/** The words that do not stand on one line. */
		function brokenWords(el: Element): string[] {
			const broken: string[] = [];
			const texts = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
			while (texts.nextNode()) {
				const text = texts.currentNode as Text;
				for (const { 0: word, index } of text.data.matchAll(/\S+/g)) {
					const range = document.createRange();
					range.setStart(text, index);
					range.setEnd(text, index + word.length);
					if (range.getClientRects().length > 1) broken.push(word);
				}
			}
			return broken;
		}
		beforeEach(() => {
			const root = document.documentElement;
			root.style.fontSize = '200%';
			onTestFinished(() => void root.style.removeProperty('font-size'));
		});

		it.each([320, 360, 390])(
			'%i px: no word breaks, the buttons stay whole inside the toast, and the tab bar is free',
			async (width) => {
				await page.viewport(width, 844);
				// A name of two words makes the bar higher still.
				const entries = ENTRIES.with(1, { href: '/trips', label: 'Side trips', primary: true });
				await render(ShellHarness, { entries });
				const bar = page.getByRole('navigation', { name: 'Primary' }).element();
				for (const show of [
					() => toast('Configuration restored', undo),
					() => toast(LONG, undo),
					() => toast('Saved', { ...undo, description: LONG }),
					() => toast.success('Configuration restored', undo),
					() => toast('Configuration restored', { ...close, ...undo }),
					() => toast.failure('Couldn’t save the configuration.', { retry: () => {} })
				]) {
					show();
					const shown = () =>
						document.querySelector<HTMLElement>('[data-sonner-toast][data-removed="false"]')!;
					await vi.waitFor(() => expect(box(shown()).bottom).toBeLessThan(box(bar).top - 14));
					expect(brokenWords(shown())).toEqual([]);
					for (const button of shown().querySelectorAll('button')) {
						expect(box(button).height).toBeGreaterThanOrEqual(44);
						expect(box(button).left).toBeGreaterThan(box(shown()).left);
						expect(box(button).right).toBeLessThan(box(shown()).right);
						expect(box(button).bottom).toBeLessThan(box(shown()).bottom);
					}
				}
			}
		);

		it('a word longer than the line breaks inside the toast', async () => {
			await page.viewport(320, 844);
			await render(ToasterHarness);
			toast('Donaudampfschifffahrtsgesellschaftskapitän', undo);
			const item = page.getByRole('listitem').filter({ hasText: 'Donau' });
			await expect.element(item).toBeVisible();
			expect(item.element().scrollWidth).toBe(item.element().clientWidth);
		});

		it('toasts on a stack keep their heights and stand clear of each other', async () => {
			await page.viewport(360, 844);
			await render(ToasterHarness);
			// svelte-sonner's own, as the kit's shows one at a time.
			sonner('Configuration restored', undo);
			sonner('Couldn’t save the configuration', undo);
			const behind = page.getByRole('listitem').filter({ hasText: 'restored' });
			const front = page.getByRole('listitem').filter({ hasText: 'save' });
			await expect.element(front).toBeVisible();
			await userEvent.hover(front);
			await vi.waitFor(() => {
				expect(box(front.element()).top - box(behind.element()).bottom).toBeCloseTo(14, 0);
				for (const item of [behind.element(), front.element()])
					expect(item.scrollHeight).toBe(item.clientHeight);
			});
			await userEvent.unhover(front);
		});
	});

	it('a new toast clears the one before, whichever way it is made (KIT-40)', async () => {
		await render(ToasterHarness);
		const shown = () => toast.getActiveToasts().length;
		for (const show of [
			() => toast('Item added'),
			() => toast.success('Item saved'),
			() => toast.failure('It did not work.'),
			() => toast.message('Item moved'),
			() => toast.promise(Promise.resolve(), { loading: 'Sending', success: 'Sent' })
		]) {
			show();
			expect(shown()).toBe(1);
		}
		const sent = page.getByRole('listitem').filter({ hasText: 'Sent' });
		await expect.element(sent).toBeVisible();
		await vi.waitFor(() => expect(page.getByRole('listitem').elements()).toHaveLength(1));
		// One that is given an id is updated in its place.
		toast('Sending', { id: 'one' });
		toast('Sent', { id: 'one' });
		expect(toast.getActiveToasts().map(({ id, title }) => [id, title])).toEqual([['one', 'Sent']]);
	});

	describe('while a toast leaves (200 ms, held here), what lies there can be tapped', () => {
		/** A button from the toast's place down to the edge of the window, as a row or the tab bar lies there. */
		async function under() {
			await page.viewport(390, 844);
			await render(ToasterHarness);
			const tapped = vi.fn();
			const button = document.createElement('button');
			button.textContent = 'Under it';
			button.style.cssText = 'position: fixed; inset: auto 0 0; height: 132px';
			button.onclick = tapped;
			document.querySelector('main')!.append(button);
			// svelte-sonner takes a toast out of the page 200 ms after it has left: never, here.
			const later = window.setTimeout;
			vi.stubGlobal('setTimeout', (...args: Parameters<typeof later>) =>
				args[1] === 200 ? 0 : later(...args)
			);
			return { tapped, button };
		}
		const toastOf = (text: string) => page.getByRole('listitem').filter({ hasText: text });

		it('once another took its place', async () => {
			const { tapped, button } = await under();
			toast('User disabled');
			await expect.poll(() => toastOf('User disabled').query()).not.toBeNull();
			toast('User enabled');
			await expect.poll(() => toastOf('User enabled').query()).not.toBeNull();
			expect(toastOf('User disabled').element().getAttribute('data-removed')).toBe('true');
			// 60 px up: below the toast in view, inside the one that leaves.
			await userEvent.click(button, { position: { x: 195, y: 72 } });
			expect(tapped).toHaveBeenCalledOnce();
		});

		it('once its time is over, but its Undo still counts', async () => {
			const { tapped, button } = await under();
			const undone = vi.fn();
			toast('User disabled', { action: { label: 'Undo', onClick: undone } });
			await expect.poll(() => toastOf('User disabled').query()).not.toBeNull();
			toast.dismiss();
			await expect
				.poll(() => toastOf('User disabled').element().getAttribute('data-removed'))
				.toBe('true');
			await userEvent.click(button, { position: { x: 100, y: 72 } });
			expect(tapped).toHaveBeenCalledOnce();
			await userEvent.click(toastOf('User disabled').getByRole('button', { name: 'Undo' }));
			expect(undone).toHaveBeenCalledOnce();
			expect(tapped).toHaveBeenCalledOnce();
		});
	});

	// KIT-62: over the page's column, not across the edge of the side nav.
	it('from 768 px a toast stands in the middle of the main column, and of the window over a sheet', async () => {
		const middle = async (text = 'Saved') => {
			const item = page.getByRole('listitem').filter({ hasText: text });
			await expect.element(item).toBeVisible();
			const { left, right } = item.element().getBoundingClientRect();
			return (left + right) / 2;
		};
		await page.viewport(768, 1024);
		const screen = await render(ShellHarness, { entries: ENTRIES });
		toast('Saved');
		await vi.waitFor(async () => expect(await middle()).toBeCloseTo((225 + 768) / 2, 0));
		await page.viewport(1280, 800);
		await vi.waitFor(async () => expect(await middle()).toBeCloseTo((225 + 1280) / 2, 0));
		await screen.getByRole('button', { name: 'Change theme' }).click();
		await expect.element(page.getByRole('dialog', { name: 'Change theme' })).toBeVisible();
		await vi.waitFor(async () => expect(await middle()).toBeCloseTo(640, 0));
		await userEvent.keyboard('{Escape}');
		await vi.waitFor(async () => expect(await middle()).toBeCloseTo((225 + 1280) / 2, 0));
		await page.viewport(390, 844);
		await vi.waitFor(async () => expect(await middle()).toBeCloseTo(195, 0));
		await screen.unmount();

		await page.viewport(844, 390);
		await render(ShellBareHarness, { entries: ENTRIES, bare: true });
		toast('Lap 12');
		await vi.waitFor(async () => expect(await middle('Lap 12')).toBeCloseTo(422, 0));
	});

	it('a toast is polite and leaves after 6 s', async () => {
		vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
		await render(ToasterHarness);
		toast('Saved');
		const item = page.getByRole('listitem').filter({ hasText: 'Saved' });
		await expect.poll(() => item.query()).not.toBeNull();
		expect(item.element().closest('[aria-live]')?.getAttribute('aria-live')).toBe('polite');
		expect(item.element().querySelector('[role="alert"]')).toBeNull();
		await vi.advanceTimersByTimeAsync(5_900);
		expect(item.query()).not.toBeNull();
		await vi.advanceTimersByTimeAsync(1_000);
		await expect.poll(() => item.query()).toBeNull();
	});

	it('toast.failure is an alert with Try again, and leaves after 9 s', async () => {
		vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
		await render(ToasterHarness);
		const retry = vi.fn();
		toast.failure('Couldn’t save.', { retry });
		const alert = page.getByRole('alert').filter({ hasText: 'Couldn’t save.' });
		await expect.poll(() => alert.query()).not.toBeNull();
		await vi.advanceTimersByTimeAsync(8_900);
		expect(alert.query()).not.toBeNull();
		await vi.advanceTimersByTimeAsync(1_000);
		await expect.poll(() => alert.query()).toBeNull();

		toast.failure('Couldn’t save.', { retry });
		await expect.poll(() => alert.query()).not.toBeNull();
		// Clicked directly: the timers are fake.
		(alert.getByRole('button', { name: 'Try again' }).element() as HTMLElement).click();
		expect(retry).toHaveBeenCalledOnce();
		await vi.advanceTimersByTimeAsync(1_000);
		await expect.poll(() => alert.query()).toBeNull();
	});
});
