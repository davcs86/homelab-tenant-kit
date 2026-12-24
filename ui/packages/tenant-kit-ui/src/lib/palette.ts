/**
 * The palette: the only tokens a tenant overrides, each with a light and a dark value (tokens.css holds the kit's
 * default). Every pair the package's contrast test names must still pass with a tenant's values.
 */
export const PALETTE_TOKENS = [
	'--background',
	'--foreground',
	'--card',
	'--card-foreground',
	'--popover',
	'--popover-foreground',
	'--primary',
	'--primary-foreground',
	'--secondary',
	'--secondary-foreground',
	'--muted',
	'--muted-foreground',
	'--accent',
	'--accent-foreground',
	'--destructive',
	'--destructive-foreground',
	'--border',
	'--input',
	'--ring',
	'--overlay',
	'--primary-ink',
	'--toast-link'
] as const;

/** The kit's fixed tokens: sizes, radii, type, shadows and fonts. A tenant never overrides them. */
export const FIXED_TOKENS = [
	'--radius',
	'--radius-xs',
	'--radius-input',
	'--radius-compact',
	'--radius-control',
	'--radius-card-item',
	'--radius-card-summary',
	'--radius-card-section',
	'--radius-button-lg',
	'--radius-sheet',
	'--radius-pill',
	'--space-unit',
	'--target-min',
	'--control-height',
	'--control-height-lg',
	'--control-height-xl',
	'--font-body',
	'--font-code',
	'--font-size-title',
	'--font-size-section',
	'--font-size-lead',
	'--font-size-body',
	'--font-size-control',
	'--font-size-input',
	'--font-size-secondary',
	'--font-size-secondary-sm',
	'--font-size-meta',
	'--font-size-meta-sm',
	'--line-height-body',
	'--heading-weight',
	'--control-weight',
	'--shadow-menu',
	'--shadow-sheet',
	'--bp-wide'
] as const;

/** A palette token's name. */
export type PaletteToken = (typeof PALETTE_TOKENS)[number];

/**
 * The pairs a palette keeps at WCAG AA contrast, in each theme: [text, background, minimum ratio], 4.5 for text and
 * 3 for a control's border and the focus ring. The package's tests run them on the default palette; a generated
 * UI's e2e/palette.spec.ts runs them on the tenant's.
 */
export const CONTRAST_PAIRS: readonly (readonly [PaletteToken, PaletteToken, number])[] = [
	['--foreground', '--background', 4.5],
	['--primary-foreground', '--primary', 4.5],
	['--muted-foreground', '--background', 4.5],
	['--destructive', '--background', 4.5],
	['--destructive-foreground', '--destructive', 4.5],
	['--card-foreground', '--card', 4.5],
	['--muted-foreground', '--card', 4.5],
	['--muted-foreground', '--muted', 4.5],
	['--secondary-foreground', '--secondary', 4.5],
	['--accent-foreground', '--accent', 4.5],
	['--popover-foreground', '--popover', 4.5],
	['--destructive', '--card', 4.5],
	['--input', '--background', 3],
	['--ring', '--background', 3],
	['--ring', '--card', 3],
	['--ring', '--popover', 3],
	// The design system's pairs: the toast is drawn inverted, on --foreground.
	['--toast-link', '--foreground', 4.5],
	['--primary-ink', '--background', 4.5],
	['--primary-ink', '--accent', 4.5],
	['--primary', '--background', 4.5],
	['--primary', '--card', 4.5]
];

/** An sRGB colour's red, green and blue, each 0 to 1; a colour outside the sRGB gamut may go past either end. */
export type Srgb = readonly [number, number, number];

/** WCAG 2's relative luminance, without clamping a channel outside the gamut. */
function luminance([r, g, b]: Srgb): number {
	const linear = (c: number) => {
		const abs = Math.abs(c);
		return abs <= 0.04045 ? c / 12.92 : (Math.sign(c) || 1) * ((abs + 0.055) / 1.055) ** 2.4;
	};
	return 0.2126 * linear(r) + 0.7152 * linear(g) + 0.0722 * linear(b);
}

/** WCAG 2's contrast ratio of two sRGB colours, from 1 to 21, in either order; alpha is not considered. */
export function contrastRatio(a: Srgb, b: Srgb): number {
	const [la, lb] = [luminance(a), luminance(b)];
	return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}
