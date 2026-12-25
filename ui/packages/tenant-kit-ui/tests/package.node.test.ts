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
	'saveFailure',
	'DrawerHost',
	'FormSheet',
	'FormFrame',
	'FormCancel',
	'ThemeSheet',
	'MIN_PASSWORD_LENGTH',
	'passwordProblem',
	'passwordProblems',
	'SetPasswordForm',
	'SsoSection',
	'SsoOutcome',
	// The design system's shell (v1.2).
	'navModel',
	'navIcons',
	// Offline status and sheet.
	'SyncStatus',
	'SyncSheet',
	// The section of signed-in devices on Account.
	'DevicesSection',
	// The form parts of the UX audit.
	'FormActions',
	'Fieldset',
	'NativeSelect',
	'EmptyState',
	'ErrorScreen',
	'RowList',
	'SENTENCES',
	// A form is sent once, and an update waits for what is typed.
	'once',
	'holdsTyped',
	// Navigation groups and the chart (v1.8).
	'navGroups',
	'Chart',
	'Menu',
	'openDrawer'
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
	Page: ['Root', 'Main', 'Aside', 'Columns', 'Grid'],
	Menu: ['Root', 'Trigger', 'Content', 'Item', 'CheckboxItem', 'Separator'],
	RadioGroup: ['Root', 'Item'],
	RowList: ['Root', 'Row'],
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
				pkg.exports['./theme'].types,
				pkg.exports['./theme'].default,
				pkg.exports['./dates'].types,
				pkg.exports['./dates'].default,
				pkg.exports['./offline'].types,
				pkg.exports['./offline'].default,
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
			// The theme's constants and parsers too, for a tenant's own Node tests (kit v1.4.2): plain Node, resolving the
			// package's name through its exports, as a test in a tenant's ui/ does.
			const theme = JSON.parse(
				execFileSync(
					'node',
					[
						'--input-type=module',
						'-e',
						"const t = await import('@hom3lab/tenant-kit-ui/theme'); console.log(JSON.stringify({ keys: Object.keys(t).sort(), themes: t.THEMES, parsed: t.parseTheme('dark'), read: t.readTheme('a=1; tenantkit_theme=light'), fallback: t.parseTheme('blue') }));"
					],
					{ cwd: pkgDir, encoding: 'utf8' }
				)
			);
			expect(theme).toEqual({
				keys: [
					'THEMES',
					'THEME_COOKIE',
					'THEME_RESOLVE_SCRIPT',
					'getTheme',
					'parseTheme',
					'readTheme',
					'resolvedTheme',
					'setTheme',
					'themeCookie'
				].sort(),
				themes: ['light', 'dark', 'auto'],
				parsed: 'dark',
				read: 'light',
				fallback: 'auto'
			});
			// The forms of dates too, for a tenant's own modules and tests that run without Svelte.
			const dates = await import(join(pkgDir, pkg.exports['./dates'].default));
			expect(Object.keys(dates).sort()).toEqual([
				'clock',
				'dayHeading',
				'dayLabel',
				'when',
				'zoneLine'
			]);
			// The offline library has no components and no $app imports: it loads in plain Node (its browser APIs are
			// touched only when called), and it is no part of the root export.
			expect(Object.keys(pkg.exports['./offline']).sort()).toEqual(['default', 'types']);
			const offline = await import(join(pkgDir, pkg.exports['./offline'].default));
			expect(Object.keys(offline).sort()).toEqual(
				[
					'OfflineError',
					'announceIdentity',
					'createOutbox',
					'openStore',
					'readIdentity',
					'removeIdentity',
					'signOutMark',
					'syncRows',
					'writeIdentity'
				].sort()
			);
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
