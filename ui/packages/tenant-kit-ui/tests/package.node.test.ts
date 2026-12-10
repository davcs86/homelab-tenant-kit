import { execFileSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { createServer } from 'vite';
import { describe, expect, it } from 'vitest';

const root = new URL('..', import.meta.url).pathname;
// The package imports SvelteKit's $app modules, which exist only inside a SvelteKit app.
const fakeKit = fileURLToPath(new URL('./app/kit.svelte.ts', import.meta.url));

const EXPORTED = [
	'THEMES',
	'THEME_COOKIE',
	'parseTheme',
	'readTheme',
	'themeCookie',
	'setTheme',
	'getTheme',
	'THEME_RESOLVE_SCRIPT',
	'resolvedTheme',
	'PALETTE_TOKENS',
	'FIXED_TOKENS',
	'CONTRAST_PAIRS',
	'contrastRatio',
	'Alert',
	'AppShell',
	'Badge',
	'Button',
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
	'AccessTokensScreen',
	// The design system's primitives (v1.2).
	'AlertDialog',
	'Checkbox',
	'Collapsible',
	'Progress',
	'RadioGroup',
	'Separator',
	'Sheet',
	'Switch',
	'Tabs',
	'Textarea',
	'Toggle',
	'ToggleGroup',
	// The design system's sheets and forms (v1.2).
	'drawerRoutes',
	'isEmbed',
	'closeDrawer',
	'savedAs',
	'failedSave',
	'DrawerHost',
	'FormSheet',
	'FormFrame',
	'FormCancel',
	'ThemeSheet',
	'MIN_PASSWORD_LENGTH',
	'passwordProblem',
	'SetPasswordForm',
	'SsoSection',
	'SsoOutcome',
	// The design system's shell (v1.2).
	'navModel'
];

// The compound primitives and the parts each exposes.
const PARTS: Record<string, string[]> = {
	AlertDialog: [
		'Root',
		'Trigger',
		'Content',
		'Header',
		'Footer',
		'Title',
		'Description',
		'Action',
		'Cancel'
	],
	Collapsible: ['Root', 'Trigger', 'Content'],
	RadioGroup: ['Root', 'Item'],
	Sheet: ['Root', 'Trigger', 'Close', 'Content', 'Header', 'Footer', 'Title', 'Description'],
	Tabs: ['Root', 'List', 'Trigger', 'Content'],
	ToggleGroup: ['Root', 'Item']
};

describe('package', () => {
	it('the package builds and its exports resolve', async () => {
		// Unpacked inside the package, so the tarball's imports resolve to its installed dependencies.
		const dir = mkdtempSync(join(root, '.pack-'));
		try {
			execFileSync('pnpm', ['run', '--silent', 'build'], { cwd: root, stdio: 'pipe' });
			execFileSync('pnpm', ['pack', '--pack-destination', dir], { cwd: root, stdio: 'pipe' });
			execFileSync('sh', ['-c', 'tar -xzf *.tgz'], { cwd: dir });
			const pkgDir = join(dir, 'package');
			const pkg = JSON.parse(readFileSync(join(pkgDir, 'package.json'), 'utf8'));

			expect(Object.keys(pkg.exports['.'])).toEqual(['types', 'svelte']);
			for (const target of [
				pkg.exports['.'].types,
				pkg.exports['.'].svelte,
				pkg.exports['./palette'].types,
				pkg.exports['./palette'].default,
				pkg.exports['./tokens.css'],
				pkg.exports['./tailwind.css']
			]) {
				expect(existsSync(join(pkgDir, target)), target).toBe(true);
			}
			expect(existsSync(join(pkgDir, 'src'))).toBe(false);
			expect(existsSync(join(pkgDir, 'tests'))).toBe(false);

			const server = await createServer({
				root: pkgDir,
				configFile: false,
				logLevel: 'silent',
				plugins: [svelte()],
				resolve: {
					alias: { '$app/navigation': fakeKit, '$app/state': fakeKit, '$app/forms': fakeKit }
				},
				server: { middlewareMode: true, hmr: false, watch: null }
			});
			try {
				const mod = await server.ssrLoadModule(join(pkgDir, pkg.exports['.'].svelte));
				expect(Object.keys(mod)).toEqual(expect.arrayContaining(EXPORTED));
				expect(Object.keys(mod.Dialog)).toEqual(
					expect.arrayContaining(['Root', 'Content', 'Title'])
				);
				for (const [name, parts] of Object.entries(PARTS)) {
					expect(Object.keys(mod[name]).sort(), name).toEqual([...parts].sort());
				}
			} finally {
				await server.close();
			}
			// A generated UI's palette.spec.ts imports the palette in Node, where no Svelte compiler runs.
			const palette = await import(join(pkgDir, pkg.exports['./palette'].default));
			expect(Object.keys(palette).sort()).toEqual(
				['CONTRAST_PAIRS', 'FIXED_TOKENS', 'PALETTE_TOKENS', 'contrastRatio'].sort()
			);
			expect(palette.CONTRAST_PAIRS.length).toBeGreaterThan(0);
			const types = readFileSync(join(pkgDir, pkg.exports['.'].types), 'utf8');
			for (const screen of ['Login', 'Account', 'Users', 'Roles', 'AccessTokens']) {
				expect(types).toContain(`${screen}Screen`);
				expect(types).toMatch(new RegExp(`\\btype ${screen}ScreenProps\\b`));
			}
			expect(Object.keys(pkg.peerDependencies).sort()).toEqual(['@sveltejs/kit', 'svelte']);
			expect(readFileSync(join(pkgDir, pkg.exports['./tailwind.css']), 'utf8')).toContain(
				"@import './tokens.css';"
			);
		} finally {
			rmSync(dir, { recursive: true, force: true });
		}
	}, 120_000);
});
