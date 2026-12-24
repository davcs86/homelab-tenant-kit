import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

const lib = new URL('../src/lib/', import.meta.url).pathname;
const server = new URL('../../tenant-kit-server/src/', import.meta.url).pathname;

const STRAIGHT = /[a-z]'(?:t|s|re|ve|ll|d|m)\b/;

const words = (text: string) =>
	text
		.replace(/<!--[\s\S]*?-->/g, '')
		.replace(/\/\*[\s\S]*?\*\//g, '')
		.replace(/^\s*\/\/.*$/gm, '');

describe('apostrophes (DESIGN 9)', () => {
	it('of what a screen says are curved', () => {
		const files = [
			...readdirSync(lib, { recursive: true, encoding: 'utf8' })
				.filter((f) => f.endsWith('.svelte'))
				.map((f) => join(lib, f)),
			join(lib, 'patterns/save-failure.ts'),
			join(lib, 'sentences.ts'),
			join(server, 'sentences.ts')
		];
		const found = files.flatMap((file) =>
			words(readFileSync(file, 'utf8'))
				.split('\n')
				.filter((line) => STRAIGHT.test(line))
		);
		expect(found).toEqual([]);
	});
});
