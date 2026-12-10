import { readFileSync } from 'node:fs';
import { converter, parse, wcagContrast } from 'culori';
import { describe, expect, it } from 'vitest';
import { CONTRAST_PAIRS, contrastRatio, PALETTE_TOKENS } from '../src/lib/palette.js';

const css = readFileSync(new URL('../src/lib/tokens.css', import.meta.url), 'utf8');

function block(selector: string): Record<string, string> {
	const start = css.indexOf(`${selector} {`);
	if (start < 0) throw new Error(`no block ${selector}`);
	const body = css.slice(start, css.indexOf('}', start));
	return Object.fromEntries([...body.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2]]));
}

const light = block(':root');
const themes = { light, dark: { ...light, ...block(":root[data-theme='dark']") } };

describe('colour contrast of the default themes (WCAG AA)', () => {
	for (const [name, tokens] of Object.entries(themes)) {
		for (const [fg, bg, min] of CONTRAST_PAIRS) {
			it(`${name}: ${fg} on ${bg} is at least ${min}:1`, () => {
				const a = parse(tokens[fg]);
				const b = parse(tokens[bg]);
				expect(a, fg).toBeDefined();
				expect(b, bg).toBeDefined();
				expect(wcagContrast(a!, b!)).toBeGreaterThanOrEqual(min);
			});
		}
	}

	// A generated UI's palette.spec.ts measures the tenant's palette with contrastRatio, on the browser's sRGB values.
	it('contrastRatio agrees with culori on every pair, and pairs palette tokens only', () => {
		const rgb = converter('rgb');
		for (const tokens of Object.values(themes)) {
			for (const [fg, bg] of CONTRAST_PAIRS) {
				expect(PALETTE_TOKENS).toContain(fg);
				expect(PALETTE_TOKENS).toContain(bg);
				const [a, b] = [rgb(parse(tokens[fg])!), rgb(parse(tokens[bg])!)];
				expect(contrastRatio([a.r, a.g, a.b], [b.r, b.g, b.b])).toBeCloseTo(wcagContrast(a, b), 10);
			}
		}
		// Either order, and the ends of the scale.
		expect(contrastRatio([0, 0, 0], [1, 1, 1])).toBeCloseTo(21, 10);
		expect(contrastRatio([1, 1, 1], [0, 0, 0])).toBeCloseTo(21, 10);
		expect(contrastRatio([0.4, 0.4, 0.4], [0.4, 0.4, 0.4])).toBe(1);
	});

	it('the three dark blocks are identical: a dark choice, a resolved dark, and the no-JS media block', () => {
		const dark = block(":root[data-theme='dark']");
		expect(block(":root[data-resolved='dark']")).toEqual(dark);
		expect(block(":root:not([data-theme='light'])")).toEqual(dark);
	});
});
