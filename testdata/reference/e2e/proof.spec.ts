import AxeBuilder from '@axe-core/playwright';
import { appendFileSync, readdirSync, readFileSync } from 'node:fs';
import { admin, expect, hydrated, signIn, test } from './reference';

// The palette proof (testdata/reference/README.md, "The palette proof"), run by scripts/reference-tenant.sh with
// --palette and --baselines: another product's own baselines of the pages the kit's components render, with that
// product's palette, compared as that product compares them (happybabytracker eed1177
// ui/tests/visual/pages.visual.spec.ts): the viewport is each baseline's frame, read from its PNG header, the capture
// is that viewport, and the tolerance is its maxDiffPixelRatio at Playwright's default per-pixel threshold
// (playwright.reference.config.ts). axe runs on every capture.
function required(name: string): string {
	const value = process.env[name];
	if (!value)
		throw new Error(`${name} is not set; run the reference through scripts/reference-tenant.sh`);
	return value;
}

/** The reference's page of each proof page: its own, outside the shell, signed in. */
const ROUTES: Record<string, string> = {
	'sign-in': '/reference/sign-in',
	'set-password': '/reference/set-password'
};

const baselines = required('REFERENCE_BASELINES');
const pages = required('REFERENCE_PAGES').split(',');
/** The app name the baselines show; the reference's pages take it as ?app=. */
const appName = required('REFERENCE_APP_NAME');

/** A PNG's width and height, from its IHDR chunk: the frame the baseline was captured in. */
function frameOf(file: string) {
	const png = readFileSync(file);
	return { width: png.readUInt32BE(16), height: png.readUInt32BE(20) };
}

/** The differing pixels Playwright counted at its default threshold, from its message, or null if none. */
function counted(message: string): number | null {
	const m = /(\d+) pixels \(ratio [\d.]+ of all image pixels\) are different/.exec(message);
	return m ? Number(m[1]) : null;
}

for (const pageName of pages) {
	test(pageName, async ({ page }, info) => {
		const route = ROUTES[pageName];
		if (!route)
			throw new Error(`no proof page ${pageName}; the proof pages are ${Object.keys(ROUTES)}`);
		const dir = `${baselines}/${info.project.name}/${pageName}`;
		const files = readdirSync(dir)
			.filter((f) => f.endsWith('.png'))
			.sort();
		expect(files.length, `baselines in ${dir}`).toBeGreaterThan(0);
		const problems: string[] = [];
		await signIn(page, admin);
		for (const file of files) {
			const id = `${info.project.name}/${pageName}/${file}`;
			const frame = frameOf(`${dir}/${file}`);
			await page.setViewportSize(frame);
			await hydrated(page, `${route}?app=${encodeURIComponent(appName)}`);
			await page.evaluate(() => document.fonts.ready);
			await page.mouse.move(0, 0);
			appendFileSync(required('REFERENCE_SEEN'), `${id}\n`);

			// The share that differs, measured: the same comparison with no pixel allowed, whose message counts them
			// (and which leaves the actual, expected and diff images in the results). It decides nothing.
			let differing = 0;
			try {
				await expect(page).toHaveScreenshot([pageName, file], { maxDiffPixels: 0, timeout: 5_000 });
			} catch (e) {
				const n = counted((e as Error).message);
				if (n === null) problems.push(`${id}: ${(e as Error).message}`);
				differing = n ?? frame.width * frame.height;
			}
			// The comparison itself: the product's tolerance, from the config.
			let verdict = 'within';
			try {
				await expect(page).toHaveScreenshot([pageName, file]);
			} catch (e) {
				verdict = 'BEYOND';
				appendFileSync(required('REFERENCE_DIFFS'), `${id}\n`);
				problems.push(`${id}: ${(e as Error).message}`);
			}
			const ratio = differing / (frame.width * frame.height);
			appendFileSync(
				required('REFERENCE_RATIOS'),
				`${id} ${frame.width}x${frame.height} ${differing} px ${ratio.toFixed(4)} ${verdict}\n`
			);

			const { violations } = await new AxeBuilder({ page }).analyze();
			for (const v of violations) {
				problems.push(`${id}: axe ${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(', ')}`);
			}
		}
		if (problems.length > 0) throw new Error(problems.join('\n\n'));
	});
}
