let probe: CanvasRenderingContext2D | null | undefined;

const hex = (channel: number) => channel.toString(16).padStart(2, '0');

/**
 * A token's colour as the canvas reads it, in sRGB hex: the chart draws on a canvas, whose library reads neither a
 * wide-gamut colour nor a custom property. `element` is where the token is read, so a value an ancestor sets counts. A token with no value, or
 * outside a browser, gives `fallback`, a colour name.
 */
export function tokenColour(element: Element, token: string, fallback = 'gray'): string {
	if (typeof document === 'undefined') return fallback;
	const value = getComputedStyle(element).getPropertyValue(token).trim();
	if (!value) return fallback;
	probe ??= Object.assign(document.createElement('canvas'), { width: 1, height: 1 }).getContext(
		'2d',
		{ willReadFrequently: true }
	);
	if (!probe) return fallback;
	probe.clearRect(0, 0, 1, 1);
	probe.fillStyle = fallback;
	probe.fillStyle = value;
	probe.fillRect(0, 0, 1, 1);
	const [r, g, b, a] = probe.getImageData(0, 0, 1, 1).data;
	return `#${hex(r)}${hex(g)}${hex(b)}${a === 255 ? '' : hex(a)}`;
}
