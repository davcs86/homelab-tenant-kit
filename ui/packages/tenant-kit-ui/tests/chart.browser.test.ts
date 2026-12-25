import { afterEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { page } from 'vitest/browser';
import type { ChartPane } from '../src/lib/index.js';
import { clock } from '../src/lib/dates.js';
import { tokenColour } from '../src/lib/components/chart/colour.js';
import { expectNoAxeViolations } from './axe.js';
import ChartHarness from './fixtures/ChartHarness.svelte';
import { renderInMain } from './render.js';

const DAY = 86400;
const START = 20_000 * DAY;
const plain = (v: number) => v.toFixed(2);

const candles = (n: number) =>
	Array.from({ length: n }, (_, i) => ({
		time: START + i * DAY,
		open: 100 + i,
		high: 102 + i,
		low: 99 + i,
		close: 100.5 + i
	}));

/** Candles, and under them a pane of two lines, the first with a gap at its head and a true zero. */
const panes = (n = 40): ChartPane[] => [
	{
		series: [
			{ type: 'candles', name: 'Price', up: '--primary', down: '--destructive', data: candles(n) }
		]
	},
	{
		name: 'Momentum',
		series: [
			{
				type: 'line',
				name: 'Fast',
				color: '--primary',
				data: candles(n).map((c, i) =>
					i === 0 ? { time: c.time } : { time: c.time, value: i - 1 }
				)
			},
			{
				type: 'line',
				name: 'Slow',
				color: '--ring',
				data: candles(n).map((c, i) => ({ time: c.time, value: i / 2 }))
			}
		]
	}
];

const plot = () => document.querySelector<HTMLElement>('[data-slot="chart-plot"]')!;
const ready = () =>
	vi.waitFor(() => expect(plot().dataset.state).toBe('ready'), { timeout: 10_000 });
/** The canvas' own pixels, as one number: it changes when what is drawn does. */
function ink(): number {
	let sum = 0;
	for (const canvas of plot().querySelectorAll('canvas')) {
		if (canvas.width === 0 || canvas.height === 0) continue;
		const { data } = canvas.getContext('2d')!.getImageData(0, 0, canvas.width, canvas.height);
		for (let i = 0; i < data.length; i += 97) sum = (sum + data[i] * (i + 1)) % 2_147_483_647;
	}
	return sum;
}
const frame = () => new Promise((done) => requestAnimationFrame(() => done(undefined)));
/** What is drawn once it has stopped changing: the library paints on a later frame, later still on a busy machine. */
async function settledInk(): Promise<number> {
	let last = -1;
	for (let same = 0; same < 3;) {
		await frame();
		await new Promise((done) => setTimeout(done, 30));
		const now = ink();
		same = now === last ? same + 1 : 0;
		last = now;
	}
	return last;
}
async function inkAfter(act: () => void | Promise<void>): Promise<number> {
	await act();
	return settledInk();
}

afterEach(async () => {
	delete document.documentElement.dataset.theme;
	await page.viewport(414, 896);
});

describe('Chart (v1.8, COMPONENTS §12)', () => {
	it('is an image with a name and a summary, 260 px and 120 px a further pane, as wide as its card', async () => {
		await page.viewport(980, 900);
		const screen = await renderInMain(ChartHarness, { panes: panes(), format: plain });
		await ready();
		const image = screen.getByRole('img', { name: 'Price of ACME' });
		await expect.element(image).toBeVisible();
		await expect
			.element(image)
			.toHaveAccessibleDescription('ACME, 40 daily bars: the last close is 139.5.');
		await expect
			.element(screen.getByText('ACME, 40 daily bars: the last close is 139.5.'))
			.toBeVisible();
		const box = plot().getBoundingClientRect();
		expect(box.height).toBe(380);
		expect(box.width).toBe(plot().parentElement!.clientWidth);
		expect(plot().querySelector('.tv-lightweight-charts')).not.toBeNull();
		expect(await settledInk()).toBeGreaterThan(0);
		await expectNoAxeViolations('component');
	});

	it('names each series once in a legend, whose marks take the series token', async () => {
		const screen = await renderInMain(ChartHarness, { panes: panes(), format: plain });
		await ready();
		const legend = screen.getByRole('list', { name: 'Series' });
		expect(
			legend
				.getByRole('listitem')
				.elements()
				.map((li) => li.textContent?.trim())
		).toEqual(['Price', 'Fast', 'Slow']);
		const marks = [...legend.element().querySelectorAll<HTMLElement>('span[aria-hidden]')];
		expect(marks.map((m) => m.style.getPropertyValue('--chart-mark'))).toEqual([
			'var(--primary)',
			'var(--destructive)',
			'var(--primary)',
			'var(--ring)'
		]);
		// A rising candle's mark is hollow, a falling one's filled: the shape tells them apart.
		expect(getComputedStyle(marks[0]).backgroundColor).toBe('rgba(0, 0, 0, 0)');
		expect(getComputedStyle(marks[1]).backgroundColor).not.toBe('rgba(0, 0, 0, 0)');
	});

	it('credits the charting library with its copyright line and a link of 44 px, outside the image, which holds no link', async () => {
		const screen = await renderInMain(ChartHarness, { panes: panes(), format: plain });
		await ready();
		const link = screen.getByRole('link', { name: 'TradingView Lightweight Charts™' });
		await expect.element(link).toHaveAttribute('href', 'https://www.tradingview.com/');
		expect(link.element().getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
		expect(plot().contains(link.element())).toBe(false);
		expect(plot().querySelectorAll('a, button')).toHaveLength(0);
		const credit = document.querySelector<HTMLElement>('[data-slot="chart-attribution"]')!;
		expect(credit.contains(link.element())).toBe(true);
		expect(credit.textContent?.replace(/\s+/g, ' ').trim()).toBe(
			'Charts by TradingView Lightweight Charts™ Copyright (c) 2025 TradingView, Inc.'
		);
		// It wraps on a small phone at 200 % text.
		await page.viewport(360, 844);
		const root = document.documentElement;
		onTestFinished(() => void root.style.removeProperty('font-size'));
		root.style.fontSize = '200%';
		expect(credit.scrollWidth).toBeLessThanOrEqual(credit.clientWidth);
	});

	it('one series needs no legend', async () => {
		const screen = await renderInMain(ChartHarness, { panes: panes().slice(0, 1) });
		await ready();
		await expect.element(screen.getByRole('list', { name: 'Series' })).not.toBeInTheDocument();
		expect(plot().getBoundingClientRect().height).toBe(260);
	});

	it('zooms with three 48 px icon buttons, each named and titled', async () => {
		const screen = await renderInMain(ChartHarness, { panes: panes(), format: plain });
		await ready();
		for (const name of ['Zoom in', 'Zoom out', 'Show all']) {
			const button = screen.getByRole('button', { name, exact: true });
			await expect.element(button).toHaveAttribute('title', name);
			const box = button.element().getBoundingClientRect();
			expect([box.width, box.height], name).toEqual([48, 48]);
		}
		// The pointer may rest on the plot from the test before, and a crosshair is ink: it starts on a button.
		const all = await inkAfter(() => screen.getByRole('button', { name: 'Zoom in' }).hover());
		const closer = await inkAfter(() => screen.getByRole('button', { name: 'Zoom in' }).click());
		expect(closer).not.toBe(all);
		const back = await inkAfter(() => screen.getByRole('button', { name: 'Show all' }).click());
		expect(back).toBe(all);
		const closest = await inkAfter(async () => {
			for (let i = 0; i < 3; i++) await screen.getByRole('button', { name: 'Zoom in' }).click();
		});
		const out = () => inkAfter(() => screen.getByRole('button', { name: 'Zoom out' }).click());
		expect([closest, all]).not.toContain(await out());
		// It ends at the first and the last point.
		for (let i = 0; i < 6; i++) await screen.getByRole('button', { name: 'Zoom out' }).click();
		const widest = await out();
		expect(await out()).toBe(widest);
	});

	it('every mark of the time axis is whole, the first and the last too', async () => {
		await page.viewport(390, 844);
		// A day starts at the first point and at the last, so both have a mark.
		const from = Date.UTC(2025, 11, 22, 0, 37) / 1000;
		const data = Array.from({ length: 73 }, (_, i) => ({ time: from + i * 3600, value: i % 7 }));
		const texts = drawnTexts();
		const screen = await renderInMain(ChartHarness, {
			panes: [{ series: [{ type: 'line', name: 'Load', data }] }],
			zone: 'UTC'
		});
		await ready();
		await inkAfter(() => screen.getByRole('button', { name: 'Zoom in' }).click());
		texts.length = 0;
		await inkAfter(() => screen.getByRole('button', { name: 'Show all' }).click());
		expect(texts.map((t) => t.text)).toEqual(expect.arrayContaining(['22 Dec', '25 Dec']));
		expect(texts.filter((t) => t.cut)).toEqual([]);
	});

	it('Chart data holds every value the plot draws: a row per time, candles as four columns, a gap as a dash, a zero as zero', async () => {
		const screen = await renderInMain(ChartHarness, { panes: panes(3), format: plain });
		await ready();
		const details = document.querySelector<HTMLDetailsElement>('[data-slot="collapsible"]')!;
		expect(details.open).toBe(false);
		await screen.getByText('Chart data', { exact: true }).click();
		const region = screen.getByRole('region', { name: 'Chart data: Price of ACME' });
		await expect.element(region).toBeVisible();
		const cells = (row: Element) =>
			[...row.querySelectorAll('th, td')].map((c) => c.textContent?.trim());
		const rows = [...region.element().querySelectorAll('tr')];
		expect(rows.map(cells)).toEqual([
			['Time', 'Price open', 'Price high', 'Price low', 'Price close', 'Fast', 'Slow'],
			['4 Oct 2024', '100.00', '102.00', '99.00', '100.50', '—', '0.00'],
			['5 Oct 2024', '101.00', '103.00', '100.00', '101.50', '0.00', '0.50'],
			['6 Oct 2024', '102.00', '104.00', '101.00', '102.50', '1.00', '1.00']
		]);
		expect(rows[1].querySelector('th')?.getAttribute('scope')).toBe('row');
		// A day is that day in every zone, so none is named.
		expect(document.querySelector('[data-slot="chart-zone"]')).toBeNull();
		await expectNoAxeViolations('component');
	});

	/** Every text the canvas is given from here on, its size in CSS px, and whether a side of the canvas cuts it. */
	function drawnTexts(): { text: string; px: number; cut: boolean }[] {
		const texts: { text: string; px: number; cut: boolean }[] = [];
		const fill = CanvasRenderingContext2D.prototype.fillText;
		vi.spyOn(CanvasRenderingContext2D.prototype, 'fillText').mockImplementation(function (
			this: CanvasRenderingContext2D,
			...args: Parameters<typeof fill>
		) {
			const px = parseFloat(/([\d.]+)px/.exec(this.font)![1]);
			const { a, d, e } = this.getTransform();
			const width = this.measureText(args[0]).width;
			const before = { center: width / 2, right: width, end: width, left: 0, start: 0 }[
				this.textAlign
			];
			const left = (args[1] - before) * a + e;
			const cut = left < -1 || left + width * a > this.canvas.width + 1;
			texts.push({ text: args[0], px: (px * d) / devicePixelRatio, cut });
			fill.apply(this, args);
		});
		onTestFinished(() => void vi.restoreAllMocks());
		return texts;
	}

	it("times are in the reader's zone or the one it is given, which it names, in one form at the axis, the crosshair and the table", async () => {
		await page.viewport(980, 900);
		const from = Date.UTC(2025, 11, 22, 8, 37) / 1000;
		const panes: ChartPane[] = [
			{
				series: [
					{
						type: 'line',
						name: 'Load',
						data: Array.from({ length: 48 }, (_, i) => ({ time: from + i * 3600, value: i % 7 }))
					}
				]
			}
		];
		const texts = drawnTexts();
		const screen = await renderInMain(ChartHarness, { panes, zone: 'America/Los_Angeles' });
		await ready();
		const image = screen.getByRole('img', { name: 'Price of ACME' });
		await image.hover();
		await inkAfter(() => {});
		await screen.getByText('Chart data', { exact: true }).click();
		const times = () =>
			[...document.querySelectorAll('tbody th')].map((th) => th.textContent?.trim());
		expect(times().slice(0, 2)).toEqual(['22 Dec 2025, 00:37', '22 Dec 2025, 01:37']);
		expect(times()).toHaveLength(48);
		await expect.element(screen.getByText('Times are in America/Los_Angeles')).toBeVisible();
		const said = new Set(texts.map((t) => t.text));
		// The crosshair's label is a row of the table; the axis has room for a clock time or a day alone.
		expect([...said].filter((t) => times().includes(t))).not.toEqual([]);
		const marks = [...said].filter((t) => /[A-Z:]/.test(t) && !times().includes(t));
		expect(marks.length).toBeGreaterThan(2);
		for (const mark of marks) expect(mark).toMatch(/^(\d\d:37|2[1-3] Dec)$/);

		// Without a zone of its own it is the reader's, which needs no line.
		await screen.rerender({ zone: undefined });
		const reader = Intl.DateTimeFormat().resolvedOptions().timeZone;
		await vi.waitFor(() => expect(times()[0]).toBe(`22 Dec 2025, ${clock(from * 1000, reader)}`));
		expect(document.querySelector('[data-slot="chart-zone"]')).toBeNull();
	});

	it('its labels are 11 px on the canvas; they and the plot grow with the size of text while it is open', async () => {
		await page.viewport(360, 844);
		const root = document.documentElement;
		onTestFinished(() => void root.style.removeProperty('font-size'));
		const texts = drawnTexts();
		await renderInMain(ChartHarness, { panes: panes(), format: plain });
		await ready();
		await inkAfter(() => {});
		expect(new Set(texts.map((t) => t.px))).toEqual(new Set([11]));
		const drawn = () => plot().firstElementChild!.getBoundingClientRect().height;
		expect(drawn()).toBe(380);
		await inkAfter(() => {
			root.style.fontSize = '200%';
		});
		texts.length = 0;
		await inkAfter(() => page.getByRole('button', { name: 'Zoom in' }).click());
		expect(new Set(texts.map((t) => t.px))).toEqual(new Set([22]));
		expect(drawn()).toBe(760);
		expect(root.scrollWidth).toBe(360);
		// The zoom buttons, 96 px each now, stay in the card.
		const edge = document.querySelector('[data-slot="chart"]')!.getBoundingClientRect().right;
		for (const name of ['Zoom in', 'Zoom out', 'Show all']) {
			const button = page.getByRole('button', { name, exact: true }).element();
			expect(button.getBoundingClientRect().right, name).toBeLessThanOrEqual(edge);
		}
	});

	it('reference lines are drawn and listed with the Chart data', async () => {
		const without = await renderInMain(ChartHarness, { panes: panes(), format: plain });
		await ready();
		const bare = await inkAfter(() => {});
		await without.rerender({
			panes: panes(),
			format: plain,
			lines: [{ label: 'Entry', value: 120 }]
		});
		expect(await inkAfter(() => {})).not.toBe(bare);
		await without.getByText('Chart data', { exact: true }).click();
		const list = without.getByRole('list', { name: 'Reference lines' });
		expect(list.element().textContent?.replace(/\s+/g, ' ').trim()).toBe('Entry: 120.00');
	});

	it('markers are numbered vertical lines, listed with the Chart data and named at the crosshair (v1.10)', async () => {
		const screen = await renderInMain(ChartHarness, { panes: panes(), format: plain });
		await ready();
		const bare = await inkAfter(() => {});
		const texts = drawnTexts();
		const markers = [
			{ time: START + 30 * DAY, label: 'Sold 10 at 130.50', color: '--destructive' },
			{ time: START + 10 * DAY, label: 'Bought 10 at 110.50' },
			{ time: START - DAY, label: 'Before the first bar' }
		];
		await screen.rerender({ panes: panes(), format: plain, markers });
		expect(await inkAfter(() => {})).not.toBe(bare);
		// The number tells two markers apart, not their colour; the one before the first bar has no place.
		const numbers = texts.filter((t) => /^[123]$/.test(t.text));
		expect(new Set(numbers.map((t) => t.text))).toEqual(new Set(['2', '3']));
		for (const t of numbers) expect(t.px, t.text).toBeCloseTo(11, 0);

		await screen.getByText('Chart data', { exact: true }).click();
		const list = screen.getByRole('list', { name: 'Markers' });
		const items = [...list.element().querySelectorAll('li')].map((li) =>
			li.textContent?.replace(/\s+/g, ' ').trim()
		);
		expect(list.element().tagName).toBe('OL');
		expect(items).toHaveLength(3);
		expect(items[0]).toMatch(/: Before the first bar$/);
		expect(items[1]).toMatch(/: Bought 10 at 110\.50$/);
		expect(items[2]).toMatch(/: Sold 10 at 130\.50$/);
		await expectNoAxeViolations('component');
	});

	it('the readout names the marker at the crosshair, after the values (v1.10)', async () => {
		// A marker at every bar, so wherever the pointer stands there is one.
		const markers = candles(40).map((c, i) => ({ time: c.time, label: `Trade ${i + 1}` }));
		const screen = await renderInMain(ChartHarness, { panes: panes(), format: plain, markers });
		await ready();
		await screen.getByRole('img', { name: 'Price of ACME' }).hover();
		const readout = document.querySelector('[data-slot="chart-readout"]')!;
		await vi.waitFor(() => expect(readout.textContent).toMatch(/Marker (\d+) Trade \1\s*$/));
		expect(readout.textContent).toMatch(/^\s*Price /);
	});

	it('a marker is drawn again in the new colours when the theme changes (v1.10)', async () => {
		await renderInMain(ChartHarness, {
			panes: panes(),
			format: plain,
			markers: [{ time: START + 10 * DAY, label: 'Bought' }]
		});
		await ready();
		const fills: string[] = [];
		const rect = CanvasRenderingContext2D.prototype.fillRect;
		vi.spyOn(CanvasRenderingContext2D.prototype, 'fillRect').mockImplementation(function (
			this: CanvasRenderingContext2D,
			...args: Parameters<typeof rect>
		) {
			// A marker's line is the only rectangle one device pixel wide and as high as its canvas; the canvas of one
			// pixel is tokenColour's own.
			const whole = this.canvas.height > 1 && args[3] === this.canvas.height;
			if (whole && args[2] <= Math.ceil(devicePixelRatio)) {
				fills.push(String(this.fillStyle));
			}
			rect.apply(this, args);
		});
		onTestFinished(() => void vi.restoreAllMocks());
		await inkAfter(() => {
			document.documentElement.dataset.theme = 'dark';
		});
		const dark = tokenColour(plot(), '--muted-foreground');
		await vi.waitFor(() => expect(fills.at(-1)).toBe(dark));
	});

	it('the source stands under the summary', async () => {
		const screen = await renderInMain(ChartHarness, {
			panes: panes(),
			source: 'Daily bars, read 24 December 2026'
		});
		await ready();
		const source = screen.getByText('Daily bars, read 24 December 2026').element();
		const summary = document.querySelector('[data-slot="chart-summary"]')!;
		expect(source.getBoundingClientRect().top).toBeGreaterThanOrEqual(
			summary.getBoundingClientRect().bottom
		);
	});

	it('with fewer than two points it says so in a sentence, draws no plot, and keeps the table', async () => {
		const screen = await renderInMain(ChartHarness, {
			panes: [{ series: [{ type: 'line', name: 'Score', data: [{ time: START, value: 3 }] }] }],
			format: plain
		});
		await expect
			.element(screen.getByText('There is not enough data to draw a chart yet.'))
			.toBeVisible();
		expect(document.querySelector('[data-slot="chart-plot"]')).toBeNull();
		await expect.element(screen.getByRole('button', { name: 'Zoom in' })).not.toBeInTheDocument();
		await expect.element(screen.getByText('Chart data', { exact: true })).toBeVisible();
		await screen.rerender({ panes: [{ series: [{ type: 'line', name: 'Score', data: [] }] }] });
		await expect.element(screen.getByText('Chart data', { exact: true })).not.toBeInTheDocument();
		await expectNoAxeViolations('component');
	});

	it('new data is drawn in the same chart; a new series builds it again', async () => {
		const screen = await renderInMain(ChartHarness, { panes: panes(20), format: plain });
		await ready();
		const canvas = plot().querySelector('canvas');
		const first = await inkAfter(() => {});
		await screen.rerender({ panes: panes(30), format: plain });
		expect(await inkAfter(() => {})).not.toBe(first);
		expect(plot().querySelector('canvas')).toBe(canvas);
		await screen.rerender({ panes: panes(30).slice(0, 1), format: plain });
		await vi.waitFor(() => expect(plot().getBoundingClientRect().height).toBe(260));
	});

	it('reads its colours again when the theme changes', async () => {
		document.documentElement.dataset.theme = 'light';
		await renderInMain(ChartHarness, { panes: panes(), format: plain });
		await ready();
		const light = await inkAfter(() => {});
		const lightPrimary = tokenColour(plot(), '--primary');
		const dark = await inkAfter(() => {
			document.documentElement.dataset.theme = 'dark';
		});
		expect(tokenColour(plot(), '--primary')).not.toBe(lightPrimary);
		expect(dark).not.toBe(light);
	});

	it('tokenColour gives a canvas colour in hex, alpha kept, and the fallback for a token with no value', () => {
		const at = document.body.appendChild(document.createElement('div'));
		try {
			at.style.setProperty('--solid', 'oklch(1 0 0)');
			at.style.setProperty('--half', 'rgb(0 0 0 / 50%)');
			expect(tokenColour(at, '--solid')).toBe('#ffffff');
			expect(tokenColour(at, '--half')).toMatch(/^#0000007f|#00000080$/);
			expect(tokenColour(at, '--none')).toBe('gray');
		} finally {
			at.remove();
		}
	});

	it('without JavaScript the plot, its legend, its zoom and its readout are not shown', () => {
		const rules: string[] = [];
		const walk = (list: CSSRuleList) => {
			for (const rule of list) {
				if (rule instanceof CSSMediaRule && /scripting:\s*none/.test(rule.conditionText)) {
					rules.push(rule.cssText);
				} else if ('cssRules' in rule) walk((rule as CSSGroupingRule).cssRules);
			}
		};
		for (const sheet of document.styleSheets) walk(sheet.cssRules);
		expect(rules.join('\n')).toMatch(/\.noscript\\:hidden\s*\{\s*display:\s*none/);
	});

	it('at 390 px and 200 % text it does not scroll the page sideways', async () => {
		await page.viewport(390, 844);
		const root = document.documentElement;
		try {
			await renderInMain(ChartHarness, { panes: panes(), format: plain });
			await ready();
			root.style.fontSize = '200%';
			await frame();
			expect(root.scrollWidth).toBe(390);
		} finally {
			root.style.fontSize = '';
		}
	});
});
