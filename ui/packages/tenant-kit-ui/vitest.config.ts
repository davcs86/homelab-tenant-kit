import { svelte } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import { playwright } from '@vitest/browser-playwright';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';

// CI installs Playwright's own Chromium; a machine with another build sets PW_CHROMIUM.
const executablePath = process.env.PW_CHROMIUM || undefined;

// SvelteKit's $app modules exist only inside a SvelteKit app; the tests use one fake for all three.
const fakeKit = fileURLToPath(new URL('./tests/app/kit.svelte.ts', import.meta.url));

export default defineConfig({
	plugins: [tailwindcss(), svelte()],
	resolve: {
		alias: { '$app/navigation': fakeKit, '$app/state': fakeKit, '$app/forms': fakeKit }
	},
	// A cold cache re-optimizes a newly imported icon mid-run and fails the first test that renders it.
	optimizeDeps: {
		include: [
			'check',
			'chevron-right',
			'circle-alert',
			'clock',
			'house',
			'key-round',
			'log-in',
			'shield-check',
			'user-round',
			'users',
			'wifi-off'
		].map((icon) => `@lucide/svelte/icons/${icon}`)
	},
	test: {
		expect: { requireAssertions: true },
		restoreMocks: true,
		projects: [
			{
				extends: true,
				test: {
					name: 'browser',
					include: ['tests/**/*.browser.test.ts'],
					setupFiles: ['tests/setup.ts'],
					browser: {
						enabled: true,
						headless: true,
						provider: playwright({ launchOptions: { executablePath } }),
						instances: [{ browser: 'chromium' }]
					}
				}
			},
			{
				extends: true,
				test: { name: 'node', environment: 'node', include: ['tests/**/*.node.test.ts'] }
			}
		]
	}
});
