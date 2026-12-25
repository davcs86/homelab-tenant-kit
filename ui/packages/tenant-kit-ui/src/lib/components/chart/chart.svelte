<script lang="ts">
	import MaximizeIcon from '@lucide/svelte/icons/maximize';
	import ZoomInIcon from '@lucide/svelte/icons/zoom-in';
	import ZoomOutIcon from '@lucide/svelte/icons/zoom-out';
	import type {
		IChartApi,
		IPaneApi,
		IPriceLine,
		ISeriesApi,
		MouseEventParams,
		SeriesType,
		Time,
		UTCTimestamp
	} from 'lightweight-charts';
	import type { HTMLAttributes } from 'svelte/elements';
	import { zoneLine } from '../../dates.js';
	import { readerZone } from '../../reader-zone.svelte.js';
	import { cn, type WithElementRef } from '../../utils.js';
	import { Button } from '../button/index.js';
	import * as Collapsible from '../collapsible/index.js';
	import * as Table from '../table/index.js';
	import { tokenColour } from './colour.js';
	import {
		ascending,
		CHART_GAP,
		chartMarkers,
		chartRows,
		CREDIT,
		defaultFormat,
		drawable,
		inDays,
		structureKey,
		tickText,
		timeText,
		type ChartLine,
		type ChartMarker,
		type ChartPane,
		type ChartSeries
	} from './data.js';
	import { markerLines } from './markers.js';

	// A chart of values over time, on a canvas (COMPONENTS §12): candles, lines, areas and bars in panes that share
	// one time scale and one crosshair. Its name and summary describe it; the Chart data table holds every value it
	// draws, and is what there is without JavaScript. Colours are tokens, read again when the theme changes.
	let {
		ref = $bindable(null),
		label,
		summary,
		panes,
		lines = [],
		markers = [],
		source,
		empty = 'There is not enough data to draw a chart yet.',
		format = defaultFormat,
		timeFormat,
		zone: ownZone,
		class: className,
		...restProps
	}: WithElementRef<Omit<HTMLAttributes<HTMLDivElement>, 'children'>, HTMLDivElement> & {
		/** The chart's accessible name. */
		label: string;
		/** What the chart shows, in a sentence: read by everyone, and the description of the image. */
		summary: string;
		panes: ChartPane[];
		/** Reference lines, each also listed with the Chart data. */
		lines?: ChartLine[];
		/** Markers at a time, such as trades, each also listed with the Chart data and named at the crosshair. */
		markers?: ChartMarker[];
		/** Where the data comes from and when it was read (PATTERNS P11). */
		source?: string;
		/** The sentence in place of a plot with fewer than two points. */
		empty?: string;
		/** How a value reads, on the scale, in the readout and in the table. */
		format?: (value: number) => string;
		/** How a time reads in the table and at the crosshair, instead of the kit's form (DESIGN 9). */
		timeFormat?: (time: number) => string;
		/** The time zone of what the chart is about, named under it; its reader's by default. */
		zone?: string;
	} = $props();

	const uid = $props.id();

	// The first pane's height and every other pane's, px (COMPONENTS §12).
	const MAIN_PANE = 260;
	const PANE = 120;
	// One width for every pane's value scale, so the plots line up.
	const SCALE_WIDTH = 64;
	const TICK_SIZE = 11;
	/** How large the reader's text is: a canvas and the text on it do not grow by themselves. */
	const textScale = () => parseFloat(getComputedStyle(document.documentElement).fontSize) / 16;
	// One step of Zoom in or Zoom out: a quarter of what shows.
	const ZOOM_STEP = 0.25;

	const table = $derived(chartRows(panes, format));
	const days = $derived(inDays(table.rows.map((r) => r.time)));
	const marks = $derived(
		chartMarkers(
			markers,
			table.rows.map((r) => r.time)
		)
	);
	const reader = readerZone();
	const zone = $derived(ownZone ?? reader.current ?? 'UTC');
	const readTime = $derived(timeFormat ?? timeText(days, Date.now(), zone));
	const hasPlot = $derived(drawable(panes));
	const seriesCount = $derived(panes.reduce((n, p) => n + p.series.length, 0));

	let plot = $state<HTMLDivElement | null>(null);
	let chart = $state.raw<IChartApi | null>(null);
	let lib: typeof import('lightweight-charts') | undefined;
	// Counted up when the theme or the size of text changes, so the colours and the ticks' size are read again.
	let themed = $state(0);
	let drawnScale = 0;
	let readout = $state.raw<{ name: string; value: string }[] | null>(null);

	type Drawn = { series: ISeriesApi<SeriesType>; spec: ChartSeries; pane: number };
	let drawn: Drawn[] = [];
	let drawnKey = '';
	let priceLines: { series: ISeriesApi<SeriesType>; line: IPriceLine }[] = [];
	let markerPanes: {
		pane: IPaneApi<Time>;
		primitive: ReturnType<typeof markerLines>['primitive'];
	}[] = [];

	const time = (t: number) => t as UTCTimestamp;

	function seriesOptions(spec: ChartSeries, at: Element) {
		if (spec.type === 'candles') {
			const up = tokenColour(at, spec.up ?? '--primary');
			const down = tokenColour(at, spec.down ?? '--muted-foreground');
			// A rising candle is hollow and a falling one filled: the shape says it, not the colour alone.
			return {
				upColor: 'transparent',
				downColor: down,
				borderVisible: true,
				borderUpColor: up,
				borderDownColor: down,
				wickUpColor: up,
				wickDownColor: down
			};
		}
		const color = tokenColour(at, spec.color ?? '--primary');
		const quiet = { priceLineVisible: false, lastValueVisible: false };
		if (spec.type === 'area') {
			return { ...quiet, lineColor: color, topColor: color, bottomColor: 'transparent' };
		}
		return { ...quiet, color };
	}

	function addSeries(c: IChartApi, spec: ChartSeries, pane: number): ISeriesApi<SeriesType> {
		const { CandlestickSeries, LineSeries, AreaSeries, HistogramSeries } = lib!;
		const kind = {
			candles: CandlestickSeries,
			line: LineSeries,
			area: AreaSeries,
			bars: HistogramSeries
		}[spec.type];
		return c.addSeries(kind, {}, pane);
	}

	function setData({ series, spec }: Drawn) {
		if (spec.type === 'candles') {
			series.setData(ascending(spec.data).map((d) => ({ ...d, time: time(d.time) })));
		} else {
			// A point with no value is whitespace: the line breaks there, and no zero is made up.
			series.setData(
				ascending(spec.data).map((d) =>
					d.value === undefined ? { time: time(d.time) } : { time: time(d.time), value: d.value }
				)
			);
		}
	}

	function height() {
		return (MAIN_PANE + PANE * Math.max(0, panes.length - 1)) * textScale();
	}

	function draw(c: IChartApi, at: HTMLDivElement) {
		const key = structureKey(panes);
		const rebuilt = key !== drawnKey;
		// Before a rebuild takes the panes away with their series.
		for (const { pane, primitive } of markerPanes) pane.detachPrimitive(primitive);
		markerPanes = [];
		if (rebuilt) {
			for (const { series } of drawn) c.removeSeries(series);
			drawn = panes.flatMap((pane, p) =>
				pane.series.map((spec) => ({ series: addSeries(c, spec, p), spec, pane: p }))
			);
			drawnKey = key;
		} else {
			const specs = panes.flatMap((pane) => pane.series);
			drawn = drawn.map((d, i) => ({ ...d, spec: specs[i] }));
		}

		const grid = tokenColour(at, '--border');
		const text = tokenColour(at, '--muted-foreground');
		const tick = tickText(days, zone);
		drawnScale = textScale();
		c.applyOptions({
			layout: {
				background: { color: 'transparent' },
				textColor: text,
				fontSize: TICK_SIZE * drawnScale,
				fontFamily: getComputedStyle(at).fontFamily,
				panes: { separatorColor: grid, separatorHoverColor: grid, enableResize: false }
			},
			grid: { vertLines: { color: grid }, horzLines: { color: grid } },
			rightPriceScale: { borderColor: grid, minimumWidth: SCALE_WIDTH },
			timeScale: {
				borderColor: grid,
				timeVisible: !days,
				tickMarkFormatter: (t: Time, starts: number) => tick(t as number, starts)
			},
			localization: { priceFormatter: format, timeFormatter: (t: Time) => readTime(t as number) }
		});
		for (const d of drawn) {
			d.series.applyOptions(seriesOptions(d.spec, at));
			setData(d);
		}

		for (const { series, line } of priceLines) {
			// A series the rebuild removed took its lines with it.
			if (drawn.some((d) => d.series === series)) series.removePriceLine(line);
		}
		priceLines = lines.flatMap((line) => {
			const on = drawn.find((d) => d.pane === (line.pane ?? 0));
			if (!on) return [];
			return [
				{
					series: on.series,
					line: on.series.createPriceLine({
						price: line.value,
						title: line.label,
						color: tokenColour(at, line.color ?? '--muted-foreground'),
						lineStyle: lib!.LineStyle.Dashed,
						lineWidth: 1,
						axisLabelVisible: true
					})
				}
			];
		});

		const placed = marks.flatMap((m) =>
			m.at === null
				? []
				: [{ at: m.at, n: m.n, colour: tokenColour(at, m.color ?? '--muted-foreground') }]
		);
		if (placed.length > 0) {
			const font = { px: TICK_SIZE * drawnScale, family: getComputedStyle(at).fontFamily };
			// A line through every pane; its number once, at its head.
			markerPanes = c.panes().map((pane, i) => {
				const lines = markerLines(c, i === 0);
				pane.attachPrimitive(lines.primitive);
				lines.set(placed, font);
				return { pane, primitive: lines.primitive };
			});
		}

		c.resize(at.clientWidth, height());
		c.panes().forEach((pane, i) => pane.setStretchFactor(i === 0 ? MAIN_PANE : PANE));
		if (rebuilt) c.timeScale().fitContent();
		at.dataset.state = 'ready';
	}

	// The chart lives as long as there is a plot to draw; the library loads in the browser only.
	$effect(() => {
		const at = plot;
		if (!at || !hasPlot) return;
		let gone = false;
		let made: IChartApi | undefined;
		let sized: ResizeObserver | undefined;
		void import('lightweight-charts').then((module) => {
			if (gone) return;
			lib = module;
			const still = matchMedia('(prefers-reduced-motion: reduce)').matches;
			made = module.createChart(at, {
				width: at.clientWidth,
				height: MAIN_PANE,
				// The library's own mark is a small link inside the image; the line under the chart stands for it.
				layout: { attributionLogo: false },
				crosshair: { mode: module.CrosshairMode.Magnet },
				// At a fixed end the library draws the outermost mark whole: "14:07", not a cut "4:07".
				timeScale: { fixLeftEdge: true, fixRightEdge: true },
				kineticScroll: { mouse: false, touch: !still }
			});
			made.subscribeCrosshairMove(onCrosshair);
			// Larger text makes the whole chart taller, and the plot no wider.
			sized = new ResizeObserver(() => {
				made?.resize(at.clientWidth, height());
				if (textScale() !== drawnScale) themed++;
			});
			sized.observe(at.parentElement ?? at);
			chart = made;
		});
		return () => {
			gone = true;
			sized?.disconnect();
			made?.remove();
			drawn = [];
			priceLines = [];
			markerPanes = [];
			drawnKey = '';
			chart = null;
			readout = null;
			delete at.dataset.state;
		};
	});

	$effect(() => {
		void themed;
		if (chart && plot) draw(chart, plot);
	});

	// The theme is the root's data-theme or data-resolved, or the device's own while it is auto.
	$effect(() => {
		const again = () => themed++;
		const root = new MutationObserver(again);
		root.observe(document.documentElement, {
			attributes: true,
			attributeFilter: ['data-theme', 'data-resolved', 'class']
		});
		const device = matchMedia('(prefers-color-scheme: dark)');
		device.addEventListener('change', again);
		return () => {
			root.disconnect();
			device.removeEventListener('change', again);
		};
	});

	function onCrosshair(param: MouseEventParams) {
		if (param.time === undefined || !param.point) {
			readout = null;
			return;
		}
		const values = drawn.map(({ series, spec }) => {
			const data = param.seriesData.get(series) as { close?: number; value?: number } | undefined;
			const value = data?.close ?? data?.value;
			return {
				name: spec.name,
				value: value === undefined ? CHART_GAP : (spec.format ?? format)(value)
			};
		});
		const here = marks.filter((m) => m.at === param.time);
		readout = [...values, ...here.map((m) => ({ name: `Marker ${m.n}`, value: m.label }))];
	}

	function zoom(direction: 1 | -1) {
		const scale = chart?.timeScale();
		const range = scale?.getVisibleLogicalRange();
		if (!scale || !range) return;
		const bars = range.to - range.from;
		// The newest bar stays where it is.
		scale.setVisibleLogicalRange({
			to: range.to,
			from: range.to - bars * (1 + direction * ZOOM_STEP)
		});
	}

	/** Gives a mark its token, through the style object: no style attribute is written. */
	function tint(node: HTMLElement, token: string) {
		const set = (value: string) => node.style.setProperty('--chart-mark', `var(${value})`);
		set(token);
		return { update: set };
	}
</script>

<div bind:this={ref} data-slot="chart" class={cn('flex flex-col gap-3', className)} {...restProps}>
	{#if hasPlot}
		<div class="flex flex-wrap items-center gap-x-3 gap-y-1 noscript:hidden">
			{#if seriesCount > 1}
				<ul
					data-slot="chart-legend"
					aria-label="Series"
					class="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-1 text-(length:--font-size-meta) text-muted-foreground"
				>
					{#each panes as pane, p (p)}
						{#each pane.series as series, i (i)}
							<li class="flex min-w-0 items-center gap-1.5">
								{#if series.type === 'candles'}
									<span
										aria-hidden="true"
										use:tint={series.up ?? '--primary'}
										class="size-2.5 shrink-0 rounded-(--radius-xs) border border-(--chart-mark)"
									></span>
									<span
										aria-hidden="true"
										use:tint={series.down ?? '--muted-foreground'}
										class="size-2.5 shrink-0 rounded-(--radius-xs) bg-(--chart-mark)"
									></span>
								{:else}
									<span
										aria-hidden="true"
										use:tint={series.color ?? '--primary'}
										class="size-2.5 shrink-0 rounded-(--radius-pill) bg-(--chart-mark)"
									></span>
								{/if}
								<span class="min-w-0 wrap-anywhere">{series.name}</span>
							</li>
						{/each}
					{/each}
				</ul>
			{/if}
			<div class="ml-auto flex flex-wrap items-center justify-end">
				<Button
					variant="ghost"
					size="icon"
					aria-label="Zoom in"
					title="Zoom in"
					onclick={() => zoom(-1)}
				>
					<ZoomInIcon aria-hidden="true" class="size-5" />
				</Button>
				<Button
					variant="ghost"
					size="icon"
					aria-label="Zoom out"
					title="Zoom out"
					onclick={() => zoom(1)}
				>
					<ZoomOutIcon aria-hidden="true" class="size-5" />
				</Button>
				<Button
					variant="ghost"
					size="icon"
					aria-label="Show all"
					title="Show all"
					onclick={() => chart?.timeScale().fitContent()}
				>
					<MaximizeIcon aria-hidden="true" class="size-5" />
				</Button>
			</div>
		</div>
		<!-- What the crosshair is on; every value is in the table too. The line keeps its height, so nothing moves. -->
		<p
			data-slot="chart-readout"
			class="flex min-h-5 flex-wrap gap-x-3 gap-y-1 text-(length:--font-size-meta) text-muted-foreground tabular-nums noscript:hidden"
		>
			{#each readout ?? [] as row (row.name)}
				<span><span class="text-foreground">{row.name}</span> {row.value}</span>
			{/each}
		</p>
		<div
			bind:this={plot}
			data-slot="chart-plot"
			role="img"
			aria-label={label}
			aria-describedby="{uid}-summary"
			class="min-h-65 w-full min-w-0 noscript:hidden"
		></div>
	{:else}
		<p data-slot="chart-empty" class="text-muted-foreground">{empty}</p>
	{/if}
	<p id="{uid}-summary" data-slot="chart-summary">{summary}</p>
	{#if source}
		<p data-slot="chart-source" class="text-(length:--font-size-secondary) text-muted-foreground">
			{source}
		</p>
	{/if}
	{#if table.rows.length > 0 && !days && zoneLine(zone, reader.current)}
		<p data-slot="chart-zone" class="text-(length:--font-size-secondary) text-muted-foreground">
			{zoneLine(zone, reader.current)}
		</p>
	{/if}
	{#if hasPlot}
		<p
			data-slot="chart-attribution"
			class="text-(length:--font-size-secondary) text-muted-foreground noscript:hidden"
		>
			Charts by
			<a
				href="https://www.tradingview.com/"
				rel="external noopener"
				class="inline-flex min-h-11 items-center text-primary-ink underline underline-offset-4"
			>
				{CREDIT.name}
			</a>
			{CREDIT.copyright}
		</p>
	{/if}
	{#if table.rows.length > 0}
		<Collapsible.Root row class="border-t">
			<Collapsible.Trigger>Chart data</Collapsible.Trigger>
			<Collapsible.Content class="flex flex-col gap-3">
				{#if lines.length > 0}
					<ul data-slot="chart-lines" aria-label="Reference lines" class="flex flex-col gap-1">
						{#each lines as line, i (i)}
							<li>{line.label}: <span class="tabular-nums">{format(line.value)}</span></li>
						{/each}
					</ul>
				{/if}
				{#if marks.length > 0}
					<ol
						data-slot="chart-markers"
						aria-label="Markers"
						class="flex list-decimal flex-col gap-1 pl-6"
					>
						{#each marks as mark (mark.n)}
							<li><span class="tabular-nums">{readTime(mark.time)}</span>: {mark.label}</li>
						{/each}
					</ol>
				{/if}
				<Table.Root label="Chart data: {label}">
					<Table.Header>
						<Table.Row>
							<Table.Head scope="col">Time</Table.Head>
							{#each table.columns as column (column.name)}
								<Table.Head scope="col" class="text-right">{column.name}</Table.Head>
							{/each}
						</Table.Row>
					</Table.Header>
					<Table.Body>
						{#each table.rows as row (row.time)}
							<Table.Row>
								<Table.Head scope="row" class="tabular-nums">{readTime(row.time)}</Table.Head>
								{#each row.cells as cell, i (i)}
									<Table.Cell class="text-right tabular-nums">{cell ?? CHART_GAP}</Table.Cell>
								{/each}
							</Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			</Collapsible.Content>
		</Collapsible.Root>
	{/if}
</div>
