import { clock, dayLabel, when } from '../../dates.js';

/** A point of a line, an area or bars: seconds since the epoch (UTC) and its value; no value is a gap. */
export type ChartPoint = { time: number; value?: number };

/** One candle: seconds since the epoch (UTC) and its four prices. */
export type ChartCandle = { time: number; open: number; high: number; low: number; close: number };

type SeriesBase = {
	/** The series' name: its legend entry, its readout label and its column in the Chart data table. */
	name: string;
	/** How a value of this series reads; the chart's `format` otherwise. */
	format?: (value: number) => string;
};

/**
 * A series of a chart. Its colours are names of tokens (`'--primary'`, or a hue token of the app's), never colours:
 * the chart reads their values, and reads them again when the theme changes.
 */
export type ChartSeries =
	| (SeriesBase & { type: 'candles'; data: ChartCandle[]; up?: string; down?: string })
	| (SeriesBase & { type: 'line' | 'area' | 'bars'; data: ChartPoint[]; color?: string });

/** A pane: series that share a value scale. Every pane of a chart shares its time scale. */
export type ChartPane = { name?: string; series: ChartSeries[] };

/** A reference line at one value of a pane's scale (the first pane unless `pane` says otherwise). */
export type ChartLine = { label: string; value: number; pane?: number; color?: string };

/**
 * A marker at one time, such as a trade: a vertical line through every pane with a number at its head. Its label is
 * read in the Markers list of the Chart data and at the crosshair; `color` is a token's name.
 */
export type ChartMarker = { time: number; label: string; color?: string };

/** A marker with its number, in order of time, and the point it stands at: none before the first point. */
export type ChartMark = ChartMarker & { n: number; at: number | null };

const CANDLE_FIELDS = ['open', 'high', 'low', 'close'] as const;

/** How a missing value reads, in the table and in the readout. */
export const CHART_GAP = '—';

/** The notice of lightweight-charts 5.2.1, which its licence asks for under every chart. */
export const CREDIT = {
	name: 'TradingView Lightweight Charts™',
	copyright: 'Copyright (c) 2025 TradingView, Inc.'
};

/** A column of the Chart data table, and a row of it: the time, then a cell per column. */
export type ChartColumn = {
	name: string;
	pane: number;
	series: number;
	/** Which price of a candle; no field for a series of points. */
	field?: (typeof CANDLE_FIELDS)[number];
};
export type ChartRow = { time: number; cells: (string | null)[] };

/**
 * Strictly ascending, unique times, which the chart requires: sorted, and the last point of a time kept. Points whose
 * time is not a finite number are left out.
 */
export function ascending<T extends { time: number }>(points: readonly T[]): T[] {
	const sorted = points.filter((p) => Number.isFinite(p.time)).sort((a, b) => a.time - b.time);
	const out: T[] = [];
	for (const p of sorted) {
		if (out.length > 0 && out[out.length - 1].time === p.time) out[out.length - 1] = p;
		else out.push(p);
	}
	return out;
}

/**
 * The markers in order of time, numbered from 1. A marker stands at the last of `times` (ascending) at or before its
 * own, as the plot has no place between two points and none past its ends. One whose time is not a number is left out.
 */
export function chartMarkers(
	markers: readonly ChartMarker[],
	times: readonly number[]
): ChartMark[] {
	return markers
		.filter((m) => Number.isFinite(m.time))
		.toSorted((a, b) => a.time - b.time)
		.map((m, i) => ({ ...m, n: i + 1, at: times.findLast((t) => t <= m.time) ?? null }));
}

/** Whether there is a plot to draw: some series with two points that have a value. */
export function drawable(panes: readonly ChartPane[]): boolean {
	return panes.some((pane) =>
		pane.series.some(
			(s) =>
				(s.type === 'candles'
					? ascending(s.data)
					: ascending(s.data).filter((p) => p.value !== undefined)
				).length >= 2
		)
	);
}

/** The shape of a chart, apart from its data: the same key means the same series in the same panes. */
export function structureKey(panes: readonly ChartPane[]): string {
	return JSON.stringify(
		panes.map((p) =>
			p.series.map((s) =>
				s.type === 'candles' ? [s.type, s.name, s.up, s.down] : [s.type, s.name, s.color]
			)
		)
	);
}

/** The table's columns: one per series, four for candles. */
export function chartColumns(panes: readonly ChartPane[]): ChartColumn[] {
	return panes.flatMap((pane, p) =>
		pane.series.flatMap((s, i): ChartColumn[] =>
			s.type === 'candles'
				? CANDLE_FIELDS.map((field) => ({ name: `${s.name} ${field}`, pane: p, series: i, field }))
				: [{ name: s.name, pane: p, series: i }]
		)
	);
}

/** Whether every time is a midnight UTC: the points are days then, and a day is that day in every zone. */
export const inDays = (times: readonly number[]): boolean => times.every((t) => t % 86400 === 0);

const calendarDate = (time: number) => new Date(time * 1000).toISOString().slice(0, 10);

/**
 * How a time reads in the table and at the crosshair (DESIGN 9): a day as `dayLabel`, a time as `when`, which here keeps
 * the clock however long ago it was, or all points of a day would read the same.
 */
export function timeText(days: boolean, now: number, zone: string): (time: number) => string {
	if (days) return (time) => dayLabel(calendarDate(time), now, zone);
	return (time) => {
		const at = clock(time * 1000, zone);
		const text = when(time * 1000, now, zone);
		return text.includes(at) ? text : `${text}, ${at}`;
	};
}

/** What a mark of the time axis starts, as the library numbers it (its `TickMarkType`). */
const STARTS = { year: 0, month: 1, day: 2, time: 3, second: 4 };

/**
 * A mark of the time axis, which has room for 8 characters: "09:37", "22 Dec", "Jan", "2027". The library starts days,
 * months and years at midnight UTC only; where it is another day in `zone` then, the mark says that day.
 */
export function tickText(days: boolean, zone: string): (time: number, starts: number) => string {
	return (time, starts) => {
		const at = time * 1000;
		if (starts >= STARTS.time) return clock(at, zone, starts === STARTS.second);
		const [day, utcDay] = [dayLabel(at, at, days ? 'UTC' : zone), dayLabel(at, at, 'UTC')];
		if (starts === STARTS.day || day !== utcDay) return day;
		return starts === STARTS.month ? day.slice(-3) : calendarDate(time).slice(0, 4);
	};
}

/** At most two decimals, in the reader's own number format. */
export const defaultFormat = (value: number): string =>
	value.toLocaleString(undefined, { maximumFractionDigits: 2 });

/**
 * The Chart data table: every time any series has, ascending, and each series' value at it. A time a series lacks,
 * and a gap, are null. It holds everything the plot and its readout show.
 */
export function chartRows(
	panes: readonly ChartPane[],
	format: (value: number) => string = defaultFormat
): { columns: ChartColumn[]; rows: ChartRow[] } {
	const columns = chartColumns(panes);
	const byTime = new Map<number, (string | null)[]>();
	const row = (time: number) => {
		let cells = byTime.get(time);
		if (!cells) byTime.set(time, (cells = columns.map(() => null)));
		return cells;
	};
	columns.forEach((column, c) => {
		const s = panes[column.pane].series[column.series];
		const read = s.format ?? format;
		if (s.type === 'candles') {
			for (const candle of ascending(s.data)) {
				row(candle.time)[c] = read(candle[column.field ?? 'close']);
			}
		} else {
			for (const point of ascending(s.data)) {
				const cells = row(point.time);
				cells[c] = point.value === undefined ? null : read(point.value);
			}
		}
	});
	const rows = [...byTime.entries()]
		.sort(([a], [b]) => a - b)
		.map(([time, cells]) => ({ time, cells }));
	return { columns, rows };
}
