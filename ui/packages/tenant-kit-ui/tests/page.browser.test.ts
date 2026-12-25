import { afterEach, describe, expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { expectNoAxeViolations } from './axe.js';
import FormColumnsHarness from './fixtures/FormColumnsHarness.svelte';
import FormColumnsSheetHarness from './fixtures/FormColumnsSheetHarness.svelte';
import PageFluidHarness from './fixtures/PageFluidHarness.svelte';
import PageFluidShellHarness from './fixtures/PageFluidShellHarness.svelte';
import PageHarness from './fixtures/PageHarness.svelte';
import PageHeaderHarness from './fixtures/PageHeaderHarness.svelte';
import PageShellHarness from './fixtures/PageShellHarness.svelte';
import { renderInMain, settled } from './render.js';

const rect = (id: string) => page.getByTestId(id).element().getBoundingClientRect();
const slot = (name: string) =>
	document.querySelector(`[data-slot="${name}"]`)!.getBoundingClientRect();
const center = (r: DOMRect) => (r.left + r.right) / 2;

afterEach(async () => {
	await page.viewport(414, 896);
});

describe('Page (KIT-06, KIT-16)', () => {
	it('below 1280 px is one column of 720 px at most, or 448 px for a form, 18 px between its blocks', async () => {
		await page.viewport(1279, 800);
		const screen = await renderInMain(PageHarness, {});
		const root = document.querySelector('[data-slot="page"]')!;
		expect(root.getAttribute('aria-busy')).toBe('false');
		expect(rect('list').width).toBe(720);
		const order = ['alert', 'list', 'more', 'note'];
		expect(rect('alert').top - slot('page-header').bottom).toBe(18);
		for (const [i, id] of order.slice(1).entries()) {
			expect(rect(id).top - rect(order[i]).bottom, id).toBe(18);
			expect(rect(id).left, id).toBe(rect('alert').left);
		}
		await expectNoAxeViolations('component');
		await screen.rerender({ width: 'form' });
		expect(rect('list').width).toBe(448);
		await page.viewport(390, 844);
		expect(rect('list').width).toBe(slot('page').width);
	});

	it('from 1280 px is 448 + 24 + 448 px, centred; the title and every other child span both', async () => {
		await page.viewport(1440, 900);
		const screen = await renderInMain(PageHarness, {});
		for (const width of ['list', 'form'] as const) {
			await screen.rerender({ width });
			expect(slot('page').width, width).toBe(920);
			expect(center(slot('page')), width).toBeCloseTo(720, 0);
			for (const wide of [slot('page-header'), rect('alert')]) expect(wide.width, width).toBe(920);
			for (const id of ['list', 'more', 'note']) expect(rect(id).width, id).toBe(448);
			expect(rect('note').left - rect('list').right).toBe(24);
			expect(rect('note').top).toBe(rect('list').top);
			expect(rect('list').top - rect('alert').bottom).toBe(18);
			expect(rect('more').top - rect('list').bottom).toBe(18);
		}
	});

	it('beside the side nav at 1280 px it is 920 px, and at 200 % text both columns give way rather than scroll', async () => {
		await page.viewport(1280, 800);
		const root = document.documentElement;
		try {
			await render(PageShellHarness);
			expect(slot('page').width).toBe(920);
			expect(root.scrollWidth).toBe(1280);
			root.style.fontSize = '200%';
			expect(root.scrollWidth).toBe(1280);
			expect(rect('note').width).toBe(rect('list').width);
			expect(rect('note').left - rect('list').right).toBe(24);
		} finally {
			root.style.fontSize = '';
		}
	});

	it('the header row has the edges of the block from 1280 px, at 200 % text too; below it is as wide as main', async () => {
		const root = document.documentElement;
		await render(PageShellHarness);
		const edges = (r: DOMRect) => [r.left, r.right];
		try {
			for (const width of [1280, 1920]) {
				await page.viewport(width, 800);
				for (const size of ['', '200%']) {
					root.style.fontSize = size;
					const name = `${width} px ${size}`;
					expect(edges(slot('app-shell-header')), name).toEqual(edges(slot('page')));
					if (!size) {
						const row = slot('app-shell-header');
						expect([row.top, row.height, row.width], name).toEqual([16, 48, 920]);
					}
				}
			}
			root.style.fontSize = '';
			for (const width of [390, 1279]) {
				await page.viewport(width, 800);
				const main = getComputedStyle(document.querySelector('main')!);
				const inner =
					document.querySelector('main')!.clientWidth - 2 * parseFloat(main.paddingLeft);
				expect(slot('app-shell-header').width, `${width} px`).toBe(inner);
			}
		} finally {
			root.style.fontSize = '';
		}
	});
});

describe('Page, fluid: a workspace (v1.8, DESIGN §2.2)', () => {
	const CARDS = ['one', 'two', 'three', 'four'];
	/** The cards' left edges, in order, as the columns they stand in. */
	const columns = () => {
		const lefts = [...new Set(CARDS.map((id) => rect(id).left))].sort((a, b) => a - b);
		return CARDS.map((id) => lefts.indexOf(rect(id).left));
	};

	it('fills the main area at every width: one column at 390 and 980 px, two at 1280, three at 1920', async () => {
		for (const [width, height, cols] of [
			[390, 844, [0, 0, 0, 0]],
			[980, 780, [0, 0, 0, 0]],
			[1280, 800, [0, 1, 0, 1]],
			[1920, 1080, [0, 1, 2, 0]]
		] as const) {
			await page.viewport(width, height);
			const screen = await render(PageFluidShellHarness);
			const main = document.querySelector('main')!;
			const inner =
				main.clientWidth -
				parseFloat(getComputedStyle(main).paddingLeft) -
				parseFloat(getComputedStyle(main).paddingRight);
			expect(slot('page').width, `${width}`).toBe(inner);
			expect(slot('page-header').width, `${width}`).toBe(inner);
			expect(rect('alert').width, `${width}`).toBe(inner);
			// A panel that takes the row has it whole (three tracks of a third each round under a pixel).
			expect(rect('chart').width, `${width}`).toBeCloseTo(inner, 0);
			expect(columns(), `${width}`).toEqual(cols);
			for (const id of CARDS) {
				expect(rect(id).width, `${width} ${id}`).toBeCloseTo(rect('one').width, 0);
				expect(rect(id).width, `${width} ${id}`).toBeGreaterThanOrEqual(Math.min(448, inner));
			}
			expect(document.documentElement.scrollWidth, `${width}`).toBe(width);
			await expectNoAxeViolations('component');
			await screen.unmount();
		}
	});

	it('18 px between its blocks and its rows, 24 px between its columns, in source order', async () => {
		await page.viewport(1280, 800);
		await render(PageFluidShellHarness);
		expect(rect('alert').top - slot('page-header').bottom).toBe(18);
		expect(slot('page-grid').top - rect('alert').bottom).toBe(18);
		expect(rect('one').top - rect('chart').bottom).toBe(18);
		expect(rect('two').top).toBe(rect('one').top);
		expect(rect('two').left - rect('one').right).toBe(24);
		expect(rect('three').top - rect('one').bottom).toBe(18);
	});

	it('the header row has the edges of the workspace at every width, 48 px high and 16 px from the top', async () => {
		const root = document.documentElement;
		await render(PageFluidShellHarness);
		const edges = (r: DOMRect) => [r.left, r.right];
		try {
			for (const width of [390, 1279, 1280, 1920]) {
				await page.viewport(width, 800);
				for (const size of ['', '200%']) {
					root.style.fontSize = size;
					const [row, name] = [slot('app-shell-header'), `${width} px ${size}`];
					expect(edges(row), name).toEqual(edges(slot('page')));
					expect(edges(row), name).toEqual(edges(slot('page-grid')));
					if (!size) expect([row.top, row.height], name).toEqual([16, 48]);
				}
			}
		} finally {
			root.style.fontSize = '';
		}
	});

	it('at 200 % text the columns give way to one rather than scroll sideways', async () => {
		await page.viewport(1280, 800);
		const root = document.documentElement;
		try {
			await render(PageFluidShellHarness);
			expect(columns()).toEqual([0, 1, 0, 1]);
			root.style.fontSize = '200%';
			expect(root.scrollWidth).toBe(1280);
			expect(columns()).toEqual([0, 0, 0, 0]);
		} finally {
			root.style.fontSize = '';
		}
	});

	it('outside a shell, in a narrow container, it is one column of the container', async () => {
		await page.viewport(390, 844);
		await renderInMain(PageFluidHarness, {});
		expect(rect('one').width).toBe(slot('page').width);
	});
});

describe("FormFrame's columns (KIT-06)", () => {
	it('a form without optional fields keeps to the left column of the 920 px block', async () => {
		await page.viewport(1440, 900);
		await renderInMain(FormColumnsHarness, { form: 'plain' });
		expect(slot('form-frame').width).toBe(920);
		expect(rect('primary').width).toBe(448);
		expect(rect('primary').left).toBe(slot('form-frame').left);
	});

	it('a form with a grid of its own keeps it', async () => {
		await page.viewport(1440, 900);
		await renderInMain(FormColumnsHarness, { form: 'own grid' });
		expect(rect('optional').left - rect('primary').right).toBe(24);
		expect(rect('optional').width).toBe(448);
	});

	it('a failed save is as wide as its form, 14 px above it', async () => {
		for (const width of [390, 1279, 1440]) {
			await page.viewport(width, 900);
			for (const form of ['plain', 'own grid', 'columns'] as const) {
				const screen = await renderInMain(FormColumnsHarness, { form, message: 'It is locked.' });
				const alert = screen.getByRole('alert').element().getBoundingClientRect();
				const own = screen.getByRole('form').element().getBoundingClientRect();
				const where = `${form} at ${width} px`;
				expect([alert.left, alert.right], where).toEqual([own.left, own.right]);
				expect(own.top - alert.bottom, where).toBe(14);
				await screen.unmount();
			}
		}
		const screen = await renderInMain(FormColumnsHarness, {
			form: 'plain',
			message: 'It is locked.',
			class: 'flex flex-col gap-5'
		});
		const alert = screen.getByRole('alert').element().getBoundingClientRect();
		const own = screen.getByRole('form').element().getBoundingClientRect();
		expect(own.top - alert.bottom, 'a frame with a gap of its own').toBe(20);
	});

	it('Page.Columns puts the optional fields right and the buttons under the left ones', async () => {
		await page.viewport(1440, 900);
		await renderInMain(FormColumnsHarness, {});
		expect(rect('summary').width).toBe(920);
		expect(rect('primary').width).toBe(448);
		expect(rect('second').top - rect('primary').bottom).toBe(14);
		expect(rect('optional').left - rect('primary').right).toBe(24);
		expect(rect('optional').top).toBe(rect('primary').top);
		expect(slot('form-actions').left).toBe(rect('primary').left);
		expect(slot('form-actions').width).toBe(448);
		expect(slot('form-actions').top - rect('second').bottom).toBe(14);
	});

	it('is one column below 1280 px, and in a sheet at any width, in the same order', async () => {
		const order = ['summary', 'primary', 'second', 'optional'];
		const oneColumn = () => {
			for (const [i, id] of order.slice(1).entries()) {
				expect(rect(id).top - rect(order[i]).bottom, id).toBe(14);
				expect(rect(id).width, id).toBe(rect('summary').width);
			}
			expect(slot('form-actions').top - rect('optional').bottom).toBe(14);
		};
		await page.viewport(1279, 900);
		const screen = await renderInMain(FormColumnsHarness, {});
		expect(rect('primary').width).toBe(448);
		oneColumn();
		await screen.unmount();
		await page.viewport(1440, 900);
		await renderInMain(FormColumnsSheetHarness, {});
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await expect.element(sheet).toBeVisible();
		await settled(sheet.element());
		oneColumn();
	});
});

describe('PageHeader (KIT-15, KIT-16)', () => {
	const parts = (screen: Awaited<ReturnType<typeof renderInMain>>) => ({
		title: screen.getByRole('heading', { level: 1 }).element().getBoundingClientRect(),
		action: screen.getByRole('button').element().getBoundingClientRect(),
		description: screen.getByText('Every report').element().getBoundingClientRect()
	});

	it('title and action share a row, centred on each other; the description is under both, full width', async () => {
		await page.viewport(390, 844);
		const screen = await renderInMain(PageHeaderHarness, {});
		const { title, action, description } = parts(screen);
		expect((title.top + title.bottom) / 2).toBeCloseTo((action.top + action.bottom) / 2, 0);
		expect(action.right).toBeCloseTo(slot('page-header').right, 0);
		expect(description.top).toBeGreaterThanOrEqual(action.bottom);
		expect(description.width).toBe(slot('page-header').width);
	});

	it('the action drops below only when the two do not fit on one line', async () => {
		await page.viewport(390, 844);
		const screen = await renderInMain(PageHeaderHarness, { title: 'Reports of the whole team' });
		const { title, action, description } = parts(screen);
		expect(action.top).toBeGreaterThanOrEqual(title.bottom);
		expect(description.top).toBeGreaterThanOrEqual(action.bottom);
	});

	it('gives 18 px to what follows; with a rule, 18 px above it and 18 px below', async () => {
		const screen = await renderInMain(PageHeaderHarness, { after: true });
		expect(rect('after').top - parts(screen).description.bottom).toBe(18);
		await screen.rerender({ rule: true });
		const header = slot('page-header');
		expect(header.bottom - 1 - parts(screen).description.bottom).toBe(18);
		expect(rect('after').top - header.bottom).toBe(18);
	});
});
