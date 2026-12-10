import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';
import { describe, expect, it } from 'vitest';

const lib = new URL('../src/lib/', import.meta.url).pathname;

// A colour stated without a token: only tokens.css holds colour values.
const RAW_COLOUR = /(?<![\w&])#[0-9a-fA-F]{3,8}\b(?![\w-])|\brgba?\(|\boklch\(/;

function files(dir: string): string[] {
	return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
		e.isDirectory() ? files(join(dir, e.name)) : [join(dir, e.name)]
	);
}

describe('no raw colour', () => {
	it('no file in src/lib outside tokens.css states a colour', () => {
		const sources = files(lib).filter((f) => relative(lib, f) !== 'tokens.css');
		expect(sources.map((f) => relative(lib, f))).toEqual(
			expect.arrayContaining(['tailwind.css', 'theme.ts', 'palette.ts'])
		);
		const found = sources.flatMap((file) =>
			readFileSync(file, 'utf8')
				.split('\n')
				.flatMap((line, i) =>
					RAW_COLOUR.test(line) ? [`${relative(lib, file)}:${i + 1}: ${line.trim()}`] : []
				)
		);
		expect(found).toEqual([]);
	});

	it('the scan catches #hex, rgb(, rgba( and oklch( and passes a fragment link', () => {
		for (const sample of [
			'color: #1a2b3c;',
			'rgb(0 0 0)',
			'rgba(0, 0, 0, 0.5)',
			'oklch(0.5 0 0)'
		]) {
			expect(RAW_COLOUR.test(sample), sample).toBe(true);
		}
		expect(RAW_COLOUR.test('<a href="#main">')).toBe(false);
	});
});
