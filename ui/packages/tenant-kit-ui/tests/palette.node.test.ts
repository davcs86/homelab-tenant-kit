import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { FIXED_TOKENS, PALETTE_TOKENS } from '../src/lib/palette.js';

const css = readFileSync(new URL('../src/lib/tokens.css', import.meta.url), 'utf8');

/** The custom properties a block declares, in order. */
function declared(selector: string): string[] {
	const start = css.indexOf(`${selector} {`);
	if (start < 0) throw new Error(`no block ${selector}`);
	const body = css.slice(start, css.indexOf('}', start));
	return [...body.matchAll(/(--[\w-]+):/g)].map((m) => m[1]);
}

const DARK_BLOCKS = [
	":root[data-theme='dark']",
	":root[data-resolved='dark']",
	":root:not([data-theme='light'])"
];

describe('the palette is the only per-tenant input', () => {
	it('every custom property in tokens.css is a palette token or a fixed token', () => {
		const all = new Set([...css.matchAll(/(--[\w-]+):/g)].map((m) => m[1]));
		const known = new Set<string>([...PALETTE_TOKENS, ...FIXED_TOKENS]);
		expect([...all].filter((name) => !known.has(name))).toEqual([]);
		expect([...known].filter((name) => !all.has(name))).toEqual([]);
	});

	it('the two lists are disjoint and hold no name twice', () => {
		expect(
			PALETTE_TOKENS.filter((name) => (FIXED_TOKENS as readonly string[]).includes(name))
		).toEqual([]);
		expect(new Set(PALETTE_TOKENS).size).toBe(PALETTE_TOKENS.length);
		expect(new Set(FIXED_TOKENS).size).toBe(FIXED_TOKENS.length);
	});

	it('the palette is every colour token of v1.1 plus --primary-ink and --toast-link', () => {
		expect([...PALETTE_TOKENS].sort()).toEqual(
			[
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
			].sort()
		);
	});

	it('every palette token has a light value and a dark value in each dark block', () => {
		expect(declared(':root')).toEqual(expect.arrayContaining([...PALETTE_TOKENS]));
		for (const selector of DARK_BLOCKS) {
			expect(declared(selector), selector).toEqual(expect.arrayContaining([...PALETTE_TOKENS]));
		}
	});

	it('a dark block sets palette tokens only', () => {
		for (const selector of DARK_BLOCKS) {
			expect(
				declared(selector).filter((name) => !(PALETTE_TOKENS as readonly string[]).includes(name)),
				selector
			).toEqual([]);
		}
	});
});
