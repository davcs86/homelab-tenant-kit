import { defineConfig } from '@playwright/test';

// The tenant's own e2e/palette.spec.ts on a palette the reference renders (testdata/reference/README.md, "The palette
// proof"), run by scripts/reference-tenant.sh with --palette: every fixed token keeps the kit's value and every contrast
// pair is at WCAG AA, in both themes (the spec sets each), at each of the design system's widths. The browser is the
// pinned image's, as in playwright.reference.config.ts.
function required(name: string): string {
	const value = process.env[name];
	if (!value)
		throw new Error(`${name} is not set; run the reference through scripts/reference-tenant.sh`);
	return value;
}

export default defineConfig({
	testDir: 'e2e',
	testMatch: 'palette.spec.ts',
	outputDir: required('REFERENCE_RESULTS'),
	workers: 1,
	retries: 0,
	forbidOnly: true,
	reporter: [['list']],
	use: {
		baseURL: required('REFERENCE_ORIGIN'),
		connectOptions: { wsEndpoint: required('REFERENCE_WS'), exposeNetwork: '<loopback>' },
		deviceScaleFactor: 1,
		locale: 'en-US',
		timezoneId: 'UTC',
		reducedMotion: 'reduce',
		extraHTTPHeaders: { 'x-forwarded-for': '198.51.100.20' },
		trace: 'off',
		screenshot: 'off',
		video: 'off'
	},
	projects: [
		{ name: 'phone', use: { viewport: { width: 390, height: 844 } } },
		{ name: 'desktop', use: { viewport: { width: 980, height: 780 } } },
		{ name: 'wide', use: { viewport: { width: 1280, height: 800 } } }
	]
});
