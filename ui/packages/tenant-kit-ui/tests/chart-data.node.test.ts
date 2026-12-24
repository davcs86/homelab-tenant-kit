import { describe, expect, it } from 'vitest';
import {
	ascending,
	chartRows,
	drawable,
	structureKey,
	timeFormatter,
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

	it('timeFormatter: UTC, to the day when every time is a midnight, to the minute otherwise', () => {
		expect(timeFormatter([DAY, 2 * DAY])(DAY)).toBe('1970-01-02');
		expect(timeFormatter([DAY, DAY + 5400])(DAY + 5400)).toBe('1970-01-02 01:30');
	});
});
