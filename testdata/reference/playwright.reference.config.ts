import { defineConfig } from '@playwright/test';

// The reference tenant's comparison (testdata/reference/README.md), run by scripts/reference-tenant.sh, which sets
// these. The browser is the pinned Playwright image's, reached at REFERENCE_WS: it loads the app on this machine's
// loopback through the connection (exposeNetwork), so its Chromium, fonts and rasteriser are the same everywhere.
function required(name: string): string {
	const value = process.env[name];
	if (!value)
		throw new Error(`${name} is not set; run the reference through scripts/reference-tenant.sh`);
	return value;
}

// The share of pixels that may differ: 0 for the kit's own baselines. Each pixel is compared exactly (threshold 0).
const tolerance = Number(process.env.REFERENCE_TOLERANCE ?? '0');
// A palette proof (README, "The palette proof") compares another product's baselines as that product does: its
// tolerance as maxDiffPixelRatio and Playwright's default per-pixel threshold (0.2), no threshold of ours. Owner
// decision 2026-12-10, after happybabytracker eed1177 ui/tests/visual/matched.ts:3-7 and pages.visual.spec.ts:41.
const proof = process.env.REFERENCE_PROOF === '1';

// The design system's three layouts (DESIGN §2, §12): the phone, the side navigation and the wide layout.
const PHONE = { width: 390, height: 844 };
const DESKTOP = { width: 980, height: 780 };
const WIDE = { width: 1280, height: 800 };

export default defineConfig({
	testDir: 'e2e/reference',
	testMatch: proof ? 'proof.spec.ts' : '*.visual.spec.ts',
	outputDir: required('REFERENCE_RESULTS'),
	snapshotPathTemplate: `${required('REFERENCE_BASELINES')}/{projectName}/{arg}{ext}`,
	// Only --update writes baselines; a comparison never does, and a missing baseline fails it.
	updateSnapshots: process.env.REFERENCE_UPDATE === '1' ? 'all' : 'none',
	workers: 1,
	retries: 0,
	forbidOnly: true,
	timeout: 180_000,
	reporter: [['list']],
	expect: {
		timeout: 15_000,
		toHaveScreenshot: proof
			? { maxDiffPixelRatio: tolerance, animations: 'disabled', caret: 'hide', scale: 'css' }
			: {
					threshold: 0,
					...(tolerance > 0 ? { maxDiffPixelRatio: tolerance } : { maxDiffPixels: 0 }),
					animations: 'disabled',
					caret: 'hide',
					scale: 'css'
				}
	},
	use: {
		baseURL: required('REFERENCE_ORIGIN'),
		connectOptions: { wsEndpoint: required('REFERENCE_WS'), exposeNetwork: '<loopback>' },
		// Raster the same pixels whatever the page did before and whatever the CPU: a whole tile at every repaint (not
		// only its changed part, whose edges antialias differently), and Skia's portable code paths, not the ones it
		// picks for the CPU it runs on. run-server takes them with --unsafe (scripts/reference-tenant.sh).
		launchOptions: { args: ['--disable-partial-raster', '--disable-skia-runtime-opts'] },
		deviceScaleFactor: 1,
		locale: 'en-US',
		timezoneId: 'UTC',
		reducedMotion: 'reduce',
		// The UI reads the client address from this header, as in the image.
		extraHTTPHeaders: { 'x-forwarded-for': '198.51.100.20' },
		trace: 'off',
		screenshot: 'off',
		video: 'off'
	},
	// The six variants of the design system's verification matrix; the 1280 px pair is named as the generated
	// playwright.visual.config.ts names it.
	projects: [
		{ name: 'phone-light', use: { viewport: PHONE, colorScheme: 'light' } },
		{ name: 'phone-dark', use: { viewport: PHONE, colorScheme: 'dark' } },
		{ name: 'desktop-light', use: { viewport: DESKTOP, colorScheme: 'light' } },
		{ name: 'desktop-dark', use: { viewport: DESKTOP, colorScheme: 'dark' } },
		{ name: 'light', use: { viewport: WIDE, colorScheme: 'light' } },
		{ name: 'dark', use: { viewport: WIDE, colorScheme: 'dark' } }
	]
});
