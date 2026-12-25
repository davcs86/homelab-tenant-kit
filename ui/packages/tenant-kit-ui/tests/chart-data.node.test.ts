import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import {
	ascending,
	chartMarkers,
	chartRows,
	drawable,
	structureKey,
	inDays,
	tickText,
	timeText,
	type ChartPane
} from '../src/lib/components/chart/data.js';

const DAY = 86400;
const plain = (v: number) => v.toFixed(2);

const PANES: ChartPane[] = [
	{
		series: [
			{
				type: 'candles',
				name: 'Price',
				data: [
					{ time: 2 * DAY, open: 2, high: 4, low: 1, close: 3 },
					{ time: DAY, open: 1, high: 3, low: 0.5, close: 2 }
				]
			}
		]
	},
	{
		name: 'Momentum',
		series: [
			{
				type: 'line',
				name: 'Fast',
				color: '--primary',
				data: [{ time: DAY }, { time: 2 * DAY, value: 0 }, { time: 3 * DAY, value: 7.123 }]
			}
		]
	}
];

describe('chart data', () => {
	it('ascending: sorted by time, the last point of a time kept, a time that is no number left out', () => {
		expect(
			ascending([
				{ time: 3, value: 1 },
				{ time: 1, value: 2 },
				{ time: 3, value: 9 },
				{ time: Number.NaN, value: 4 }
			])
		).toEqual([
			{ time: 1, value: 2 },
			{ time: 3, value: 9 }
		]);
	});

	it('drawable: needs two points with a value in some series; a gap is not a point', () => {
		expect(drawable(PANES)).toBe(true);
		expect(drawable([])).toBe(false);
		expect(
			drawable([{ series: [{ type: 'line', name: 'a', data: [{ time: 1, value: 1 }] }] }])
		).toBe(false);
		expect(
			drawable([
				{ series: [{ type: 'line', name: 'a', data: [{ time: 1, value: 1 }, { time: 2 }] }] }
			])
		).toBe(false);
	});

	it('structureKey: the same for new data, another for a new series, pane or colour token', () => {
		const more = structuredClone(PANES);
		(more[1].series[0].data as { time: number; value?: number }[]).push({
			time: 4 * DAY,
			value: 1
		});
		expect(structureKey(more)).toBe(structureKey(PANES));
		const recoloured = structuredClone(PANES);
		(recoloured[1].series[0] as { color?: string }).color = '--ring';
		expect(structureKey(recoloured)).not.toBe(structureKey(PANES));
		expect(structureKey(PANES.slice(0, 1))).not.toBe(structureKey(PANES));
	});

	it('chartRows: every time of any series, ascending; four columns for candles; a gap and a missing time are null, a zero is kept', () => {
		const { columns, rows } = chartRows(PANES, plain);
		expect(columns.map((c) => c.name)).toEqual([
			'Price open',
			'Price high',
			'Price low',
			'Price close',
			'Fast'
		]);
		expect(rows).toEqual([
			{ time: DAY, cells: ['1.00', '3.00', '0.50', '2.00', null] },
			{ time: 2 * DAY, cells: ['2.00', '4.00', '1.00', '3.00', '0.00'] },
			{ time: 3 * DAY, cells: [null, null, null, null, '7.12'] }
		]);
	});

	it("chartRows: a series' own format wins over the chart's", () => {
		const { rows } = chartRows(
			[
				{
					series: [
						{
							type: 'bars',
							name: 'Volume',
							format: (v) => `${v} sh`,
							data: [{ time: DAY, value: 12 }]
						}
					]
				}
			],
			plain
		);
		expect(rows).toEqual([{ time: DAY, cells: ['12 sh'] }]);
	});

	const at = (iso: string) => Date.parse(iso) / 1000;
	const NOW = Date.parse('2026-12-24T18:00:00Z');
	const [MADRID, LA] = ['Europe/Madrid', 'America/Los_Angeles'];

	it('inDays: the points are days when every time is a midnight UTC', () => {
		expect(inDays([DAY, 2 * DAY])).toBe(true);
		expect(inDays([DAY, DAY + 5400])).toBe(false);
	});

	it('timeText: a day is that day in every zone; a time is in the zone, and an earlier year keeps it', () => {
		for (const zone of ['UTC', MADRID, LA]) {
			const day = timeText(true, NOW, zone);
			expect(day(at('2026-12-22T00:00:00Z')), zone).toBe('22 Dec');
			expect(day(at('2025-12-22T00:00:00Z')), zone).toBe('22 Dec 2025');
		}
		for (const [iso, zone, text] of [
			['2026-12-24T08:37:00Z', MADRID, '09:37'],
			['2026-12-23T08:37:00Z', MADRID, 'Yesterday 09:37'],
			['2026-12-22T08:37:00Z', MADRID, '22 Dec, 09:37'],
			['2026-12-22T07:59:00Z', LA, '21 Dec, 23:59'],
			['2025-12-22T08:37:00Z', MADRID, '22 Dec 2025, 09:37'],
			['2027-01-05T08:37:00Z', MADRID, '5 Jan 2027, 09:37']
		]) {
			expect(timeText(false, NOW, zone)(at(iso)), `${iso} ${zone}`).toBe(text);
		}
	});

	it('the credit is the notice of the charting library that is installed', () => {
		const read = (path: string) => readFileSync(new URL(path, import.meta.url), 'utf8');
		const [, noted] = /notice of lightweight-charts ([\d.]+),/.exec(
			read('../src/lib/components/chart/data.ts')
		)!;
		const { version } = JSON.parse(read('../node_modules/lightweight-charts/package.json'));
		expect(
			noted,
			"lightweight-charts was updated: look at the library's NOTICE file of the new version, correct CREDIT in data.ts if the text changed, and name the new version in its comment."
		).toBe(version);
	});

	it('tickText: what a mark of the axis starts, in 8 characters; the day it is where the zone is on another', () => {
		const [year, month, day, time, second] = [0, 1, 2, 3, 4];
		const midnight = at('2027-01-01T00:00:00Z');
		for (const zone of ['UTC', MADRID, LA]) {
			const tick = tickText(true, zone);
			expect(
				[year, month, day].map((s) => tick(midnight, s)),
				zone
			).toEqual(['2027', 'Jan', '1 Jan']);
		}
		const marks = [year, month, day, time, second];
		expect(marks.map((s) => tickText(false, MADRID)(midnight, s))).toEqual([
			'2027',
			'Jan',
			'1 Jan',
			'01:00',
			'01:00:00'
		]);
		expect(marks.map((s) => tickText(false, LA)(midnight, s))).toEqual([
			'31 Dec',
			'31 Dec',
			'31 Dec',
			'16:00',
			'16:00:00'
		]);
	});
});

describe('chartMarkers (v1.10, COMPONENTS §12)', () => {
	const times = [DAY, 2 * DAY, 4 * DAY];

	it('numbers the markers in order of time, whatever order they come in', () => {
		const marks = chartMarkers(
			[
				{ time: 4 * DAY, label: 'Sold' },
				{ time: DAY, label: 'Bought' }
			],
			times
		);
		expect(marks.map((m) => [m.n, m.label, m.at])).toEqual([
			[1, 'Bought', DAY],
			[2, 'Sold', 4 * DAY]
		]);
	});

	it('stands at the last point at or before its time: the plot has no place between two points', () => {
		const [between, after] = chartMarkers(
			[
				{ time: 3 * DAY, label: 'Between' },
				{ time: 9 * DAY, label: 'After the last' }
			],
			times
		);
		expect(between.at).toBe(2 * DAY);
		expect(between.time).toBe(3 * DAY);
		expect(after.at).toBe(4 * DAY);
	});

	it('a marker before the first point has no place in the plot, and keeps its number for the list', () => {
		const [early, first] = chartMarkers(
			[
				{ time: DAY, label: 'First' },
				{ time: 0, label: 'Early' }
			],
			times
		);
		expect([early.n, early.label, early.at]).toEqual([1, 'Early', null]);
		expect([first.n, first.at]).toEqual([2, DAY]);
	});

	it('leaves out a marker whose time is not a number, and keeps two at one time', () => {
		const marks = chartMarkers(
			[
				{ time: Number.NaN, label: 'No time' },
				{ time: 2 * DAY, label: 'Bought' },
				{ time: 2 * DAY, label: 'Sold' }
			],
			times
		);
		expect(marks.map((m) => [m.n, m.label])).toEqual([
			[1, 'Bought'],
			[2, 'Sold']
		]);
	});
});
