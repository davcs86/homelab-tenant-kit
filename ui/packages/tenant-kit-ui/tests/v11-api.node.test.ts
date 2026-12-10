import { execFileSync } from 'node:child_process';
import { copyFileSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join, relative } from 'node:path';
import { describe, expect, it } from 'vitest';

const root = new URL('..', import.meta.url).pathname;
const fixture = join(root, 'tests/fixtures/V11Api.svelte');

// kit-ui v1.1's public names (its index.ts at v1.1): a v1.1 tenant's pages may import any of them.
const V11_EXPORTS = [
	'THEMES',
	'THEME_COOKIE',
	'parseTheme',
	'readTheme',
	'themeCookie',
	'setTheme',
	'getTheme',
	'cn',
	'Alert',
	'AppShell',
	'Badge',
	'badgeVariants',
	'Button',
	'buttonVariants',
	'Card',
	'Dialog',
	'Field',
	'FormErrorSummary',
	'Input',
	'Label',
	'PageHeader',
	'Spinner',
	'Table',
	'Toaster',
	'toast',
	'LoginScreen',
	'AccountScreen',
	'UsersScreen',
	'RolesScreen',
	'AccessTokensScreen'
];

/** Runs svelte-check over src and one fixture only; returns its exit status and output. */
function svelteCheck(file: string): { status: number; output: string } {
	// Inside the package (the dist ignore pattern covers `.pack-*`), so the fixture resolves its imports.
	const dir = mkdtempSync(join(root, '.pack-v11-'));
	try {
		const copy = join(dir, 'V11Api.svelte');
		writeFileSync(
			copy,
			readFileSync(file, 'utf8').replaceAll("'../../src/lib/index.js'", "'../src/lib/index.js'")
		);
		writeFileSync(
			join(dir, 'tsconfig.json'),
			JSON.stringify({ extends: '../tsconfig.json', include: ['../src', './V11Api.svelte'] })
		);
		try {
			const output = execFileSync(
				'pnpm',
				[
					'exec',
					'svelte-check',
					'--tsconfig',
					relative(root, join(dir, 'tsconfig.json')),
					'--fail-on-warnings',
					'--output',
					'machine'
				],
				{ cwd: root, stdio: 'pipe', encoding: 'utf8' }
			);
			return { status: 0, output };
		} catch (err) {
			const e = err as { status: number; stdout: string; stderr: string };
			return { status: e.status, output: `${e.stdout}${e.stderr}` };
		}
	} finally {
		rmSync(dir, { recursive: true, force: true });
	}
}

describe('the v1.1 API', () => {
	it('the fixture imports every v1.1 export', () => {
		const source = readFileSync(fixture, 'utf8');
		const block = source.match(/import \{([^}]+)\} from '\.\.\/\.\.\/src\/lib\/index\.js'/)![1];
		const imported = block
			.split(',')
			.map((name) => name.trim())
			.filter((name) => name && !name.startsWith('type '));
		expect(imported).toEqual(expect.arrayContaining(V11_EXPORTS));
	});

	it('every v1.1 export, prop, variant and size still compiles', () => {
		const { status, output } = svelteCheck(fixture);
		expect(output).toMatch(/COMPLETED .* 0 ERRORS 0 WARNINGS/);
		expect(status).toBe(0);
	}, 120_000);

	it('the check fails on a fixture that uses an API kit-ui does not have', () => {
		const dir = mkdtempSync(join(root, '.pack-v11-broken-'));
		try {
			const broken = join(dir, 'V11Api.svelte');
			copyFileSync(fixture, broken);
			writeFileSync(
				broken,
				readFileSync(broken, 'utf8').replace(
					'<Button>Default</Button>',
					'<Button size="huge">X</Button>'
				)
			);
			const { status, output } = svelteCheck(broken);
			expect(output).toContain('huge');
			expect(status).not.toBe(0);
		} finally {
			rmSync(dir, { recursive: true, force: true });
		}
	}, 120_000);
});
