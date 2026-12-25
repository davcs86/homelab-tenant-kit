import type {
	IChartApi,
	IPanePrimitive,
	IPrimitivePaneRenderer,
	UTCTimestamp
} from 'lightweight-charts';

/** What the plot draws of a marker: the point it stands at, its number, and its colour as the canvas takes it. */
export type DrawnMark = { at: number; n: number; colour: string };

type Target = Parameters<IPrimitivePaneRenderer['draw']>[0];

/** Between a marker's line and its number, and over the number, CSS px. */
const GAP = 3;

/**
 * The markers of one pane: a line one pixel wide from its top to its bottom at each marker's point, and, where
 * `numbered`, the marker's number beside the head of its line. The number tells markers apart, not the colour.
 */
export function markerLines(chart: IChartApi, numbered: boolean) {
	let marks: DrawnMark[] = [];
	let font = { px: 11, family: 'sans-serif' };
	let update: (() => void) | undefined;

	function draw(target: Target) {
		target.useBitmapCoordinateSpace(
			({ context, horizontalPixelRatio, verticalPixelRatio, bitmapSize }) => {
				const width = Math.max(1, Math.round(horizontalPixelRatio));
				context.font = `${font.px * verticalPixelRatio}px ${font.family}`;
				context.textBaseline = 'top';
				for (const mark of marks) {
					const x = chart.timeScale().timeToCoordinate(mark.at as UTCTimestamp);
					if (x === null) continue;
					const at = Math.round(x * horizontalPixelRatio);
					context.fillStyle = mark.colour;
					context.fillRect(at - Math.floor(width / 2), 0, width, bitmapSize.height);
					if (!numbered) continue;
					const text = String(mark.n);
					const gap = GAP * horizontalPixelRatio;
					// Beside the line on the side that has room, so the number is whole at the plot's right edge.
					const fits = at + gap + context.measureText(text).width <= bitmapSize.width;
					context.textAlign = fits ? 'left' : 'right';
					context.fillText(text, fits ? at + gap : at - gap, GAP * verticalPixelRatio);
				}
			}
		);
	}

	const primitive: IPanePrimitive = {
		attached: ({ requestUpdate }) => {
			update = requestUpdate;
		},
		detached: () => {
			update = undefined;
		},
		paneViews: () => [{ renderer: () => ({ draw }) }]
	};

	return {
		primitive,
		/** What to draw from now on; the font is the axis labels' own. */
		set(next: DrawnMark[], nextFont: { px: number; family: string }) {
			marks = next;
			font = nextFont;
			update?.();
		}
	};
}
