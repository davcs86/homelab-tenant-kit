import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { SENTENCES } from '../src/lib/sentences.js';

// The kit's design system (ui/design-system/), which the generated tenants vendor as .agents/design-system/.
const docsDir = new URL('../../../design-system/', import.meta.url).pathname;
const lib = new URL('../src/lib/', import.meta.url).pathname;

const docs: Record<string, string> = Object.fromEntries(
	readdirSync(docsDir)
		.filter((f) => f.endsWith('.md'))
		.map((f) => [f, readFileSync(join(docsDir, f), 'utf8')])
);
const source = readFileSync(join(docsDir, 'SOURCE'), 'utf8');

type Exports = { names: Set<string>; namespaces: Map<string, Set<string>> };

function resolveModule(from: string, spec: string): string {
	const p = join(dirname(from), spec);
	const ts = p.replace(/\.js$/, '.ts');
	return existsSync(ts) ? ts : p;
}

/** The names a module exports, following `export *` and `export * as` through the package's own files. */
function exportsOf(file: string): Exports {
	const text = readFileSync(file, 'utf8')
		.replace(/\/\*[\s\S]*?\*\//g, '')
		.replace(/^\s*\/\/.*$/gm, '');
	const names = new Set<string>();
	const namespaces = new Map<string, Set<string>>();
	for (const m of text.matchAll(/export\s+\*\s+as\s+(\w+)\s+from\s+'([^']+)'/g)) {
		names.add(m[1]);
		namespaces.set(m[1], exportsOf(resolveModule(file, m[2])).names);
	}
	for (const m of text.matchAll(/export\s+\*\s+from\s+'([^']+)'/g)) {
		const inner = exportsOf(resolveModule(file, m[1]));
		inner.names.forEach((n) => names.add(n));
		inner.namespaces.forEach((v, k) => namespaces.set(k, v));
	}
	for (const m of text.matchAll(
		/export\s+(?:declare\s+)?(?:const|let|function|class|type|interface|enum)\s+(\w+)/g
	)) {
		names.add(m[1]);
	}
	for (const m of text.matchAll(/export\s+(?:type\s+)?\{([^}]*)\}/g)) {
		for (const part of m[1].split(',')) {
			const name = part
				.trim()
				.replace(/^type\s+/, '')
				.split(/\s+as\s+/)
				.pop()!
				.trim();
			if (name) names.add(name);
		}
	}
	return { names, namespaces };
}

const exported = exportsOf(join(lib, 'index.ts'));

/** The inline code spans of a Markdown text, outside fenced blocks. */
function codeSpans(text: string): string[] {
	const prose = text.replace(/^```[\s\S]*?^```/gm, '');
	return [...prose.matchAll(/`([^`\n]+)`/g)].map((m) => m[1]);
}

// A span that names a component or pattern: `Button`, `FormSheet`, `Sheet.Content`.
const COMPONENT_NAME = /^[A-Z][A-Za-z0-9]*(?:\.[A-Z][A-Za-z0-9]*)?$/;

function isExported(name: string): boolean {
	const [head, part] = name.split('.');
	if (part === undefined) return exported.names.has(head);
	return exported.namespaces.get(head)?.has(part) ?? false;
}

// Tenant domain words: the kit's design docs describe no tenant (spec §2's anti-goal; OQ-14).
const DENYLIST = /\b(?:kid|child|tracker|guardian|caregiver|milestone|vaccine|dose|parent)/gi;

/** A heading's key: its number (§3.2, P9), `title` for the document's h1, or else its text. */
function headingKey(heading: string): string {
	const m = /^(#+)\s+(.*?)\s*(?:<!--.*-->)?\s*$/.exec(heading);
	if (!m) throw new Error(`not a heading: ${heading}`);
	const [, hashes, text] = m;
	const numbered = /^(P\d+|\d+(?:\.\d+)*)\.?(?:\s|$)/.exec(text);
	if (numbered) return numbered[1].startsWith('P') ? numbered[1] : `§${numbered[1]}`;
	return hashes.length === 1 ? 'title' : text;
}

/** The headings of a Markdown text, outside fenced blocks. */
function headings(text: string): string[] {
	return text
		.replace(/^```[\s\S]*?^```/gm, '')
		.split('\n')
		.filter((l) => /^#{1,6}\s/.test(l));
}

// SOURCE lists each source file's headings, as `git show <commit>:<path>` prints them: "DESIGN: ## 3.2 ...".
const sourceHeadings = [...source.matchAll(/^([A-Z]+): (#{1,6} .*)$/gm)].map(([, file, h]) => ({
	file,
	heading: h,
	key: `${file} ${headingKey(h)}`
}));

// SECTIONS.md's rows: | <source key> | <kit sections, "; "-separated> | <how it is carried> |
const HOW = ['generic rule', 'worked example', 'generic rule and worked example'];
const sectionRows = docs['SECTIONS.md']
	.split('\n')
	.filter((l) => /^\|\s*[A-Z]+ /.test(l))
	.map((l) => {
		const cells = l
			.split('|')
			.slice(1, -1)
			.map((c) => c.trim());
		return { source: cells[0], kit: cells[1].split(/;\s*/), how: cells[2] };
	});

describe('the design docs', () => {
	it('hold the eight documents and the SOURCE', () => {
		expect(Object.keys(docs).sort()).toEqual(
			[
				'AGENTS.md',
				'COMPONENTS.md',
				'DESIGN.md',
				'PALETTE.md',
				'PATTERNS.md',
				'README.md',
				'SECTIONS.md',
				'VERIFICATION.md'
			].sort()
		);
		expect(source).toMatch(/^commit: [0-9a-f]{40}$/m);
	});

	it('every component and pattern COMPONENTS.md and PATTERNS.md name is exported', () => {
		const named = ['COMPONENTS.md', 'PATTERNS.md'].flatMap((f) =>
			codeSpans(docs[f])
				.filter((s) => COMPONENT_NAME.test(s))
				.map((s) => ({ f, s }))
		);
		expect(named.length).toBeGreaterThan(40);
		expect(named.filter(({ s }) => !isExported(s)).map(({ f, s }) => `${f}: ${s}`)).toEqual([]);
	});

	it('every export, and every part of a compound component, is documented', () => {
		const documented = new Set(
			Object.values(docs)
				.flatMap(codeSpans)
				.flatMap((s) =>
					[...s.matchAll(/[A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)?/g)].map((m) => m[0])
				)
		);
		const missing = [...exported.names].filter((n) => !documented.has(n));
		for (const [ns, parts] of exported.namespaces) {
			missing.push(...[...parts].map((p) => `${ns}.${p}`).filter((n) => !documented.has(n)));
		}
		expect(exported.names.size).toBeGreaterThan(60);
		expect(missing).toEqual([]);
	});

	it('hold every sentence of SENTENCES, letter for letter', () => {
		const text = `${docs['DESIGN.md']}${docs['PATTERNS.md']}`.replace(/\s+/g, ' ');
		expect(Object.values(SENTENCES).filter((s) => !text.includes(`"${s}"`))).toEqual([]);
	});

	it('the export scan follows export * and export * as, and reads type exports', () => {
		expect(isExported('Button')).toBe(true);
		expect(isExported('Sheet.Footer')).toBe(true);
		expect(isExported('THEMES')).toBe(true);
		expect(isExported('LoginScreenProps')).toBe(true);
		expect(isExported('Sheet.Nothing')).toBe(false);
		expect(isExported('Select')).toBe(false);
	});

	it('name no tenant domain term', () => {
		const found = Object.entries(docs).flatMap(([f, text]) =>
			text
				.split('\n')
				.flatMap((line, i) => [...line.matchAll(DENYLIST)].map((m) => `${f}:${i + 1}: ${m[0]}`))
		);
		expect(found).toEqual([]);
		for (const word of ['Children', 'a dose', 'parents', 'Trackers', 'kid']) {
			expect(word.match(DENYLIST), word).not.toBeNull();
		}
		for (const word of ['transparent', 'apparent', 'skid']) {
			expect(word.match(DENYLIST), word).toBeNull();
		}
	});

	it('SECTIONS.md carries every section of the source in a kit section that exists (OQ-14)', () => {
		expect(new Set(sourceHeadings.map((h) => h.file))).toEqual(
			new Set(['DESIGN', 'COMPONENTS', 'PATTERNS', 'VERIFICATION', 'README', 'AGENTS'])
		);
		expect(sourceHeadings.filter((h) => h.file === 'DESIGN').length).toBe(31);
		expect(sourceHeadings.filter((h) => h.file === 'COMPONENTS').length).toBe(15);
		expect(sourceHeadings.filter((h) => h.file === 'PATTERNS').length).toBe(15);

		const sourceKeys = sourceHeadings.map((h) => h.key);
		expect(new Set(sourceKeys).size, 'source keys are unique').toBe(sourceKeys.length);
		const mapped = sectionRows.map((r) => r.source);
		expect(
			sourceKeys.filter((k) => !mapped.includes(k)),
			'unmapped'
		).toEqual([]);
		expect(
			mapped.filter((k) => !sourceKeys.includes(k)),
			'not in SOURCE'
		).toEqual([]);
		expect(new Set(mapped).size, 'mapped once').toBe(mapped.length);

		const kitKeys = new Set(
			Object.entries(docs).flatMap(([f, text]) =>
				headings(text).map((h) => `${f} ${headingKey(h)}`)
			)
		);
		const problems = sectionRows.flatMap((r) => [
			...r.kit.filter((k) => !kitKeys.has(k)).map((k) => `${r.source}: no kit section ${k}`),
			...(HOW.includes(r.how) ? [] : [`${r.source}: "${r.how}" is not one of ${HOW.join(', ')}`])
		]);
		expect(problems).toEqual([]);
	});

	it('reads a heading key by number, as the title, or by its text', () => {
		expect(headingKey('### 2.1 Wide two-column (≥ 1280 px) <!-- wide:v1 -->')).toBe('§2.1');
		expect(headingKey('## 0. Layers and files')).toBe('§0');
		expect(headingKey('## P9. Something')).toBe('P9');
		expect(headingKey('# Design system: core rules')).toBe('title');
		expect(headingKey('### Drawer-first routing')).toBe('Drawer-first routing');
	});
});
