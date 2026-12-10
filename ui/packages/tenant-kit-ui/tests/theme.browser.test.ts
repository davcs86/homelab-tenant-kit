import { afterEach, describe, expect, it } from 'vitest';
import { cdp } from 'vitest/browser';
import {
	getTheme,
	parseTheme,
	readTheme,
	resolvedTheme,
	setTheme,
	THEME_COOKIE,
	THEME_RESOLVE_SCRIPT,
	themeCookie,
	THEMES,
	type Theme
} from '../src/lib/index.js';

const background = () =>
	getComputedStyle(document.documentElement).getPropertyValue('--background').trim();

/** Emulates the device's colour scheme, as a phone or a desktop set to dark would report it. */
async function scheme(value: 'light' | 'dark' | ''): Promise<void> {
	await cdp().send('Emulation.setEmulatedMedia', {
		features: [{ name: 'prefers-color-scheme', value }]
	});
}

/** Runs the head script in `doc`, as the server-rendered page does before first paint. */
function runResolveScript(doc: Document = document): void {
	const script = doc.createElement('script');
	script.textContent = THEME_RESOLVE_SCRIPT;
	doc.head.append(script);
	script.remove();
}

afterEach(async () => {
	document.cookie = `${THEME_COOKIE}=; Path=/; Max-Age=0`;
	localStorage.removeItem(THEME_COOKIE);
	delete document.documentElement.dataset.theme;
	delete document.documentElement.dataset.resolved;
	await scheme('');
});

describe('theme', () => {
	it('the theme helper round-trips light, dark and auto', () => {
		for (const theme of THEMES) {
			setTheme(theme);
			expect(getTheme()).toBe(theme);
			expect(readTheme(`other=1; ${themeCookie(theme, false).split(';')[0]}`)).toBe(theme);
			expect(document.documentElement.dataset.theme).toBe(theme);
		}
	});

	it('an unknown or missing value is auto', () => {
		expect(parseTheme('sepia')).toBe('auto');
		expect(parseTheme(undefined)).toBe('auto');
		expect(readTheme('')).toBe('auto');
		expect(getTheme()).toBe('auto');
	});

	it('setTheme stores and applies auto for a value that is not a theme', () => {
		setTheme('sepia; Path=/admin' as Theme);
		expect(document.cookie).toBe(`${THEME_COOKIE}=auto`);
		expect(document.documentElement.dataset.theme).toBe('auto');
	});

	it('the cookie is site-wide, lasts a year, and is Secure on https', () => {
		expect(themeCookie('dark', false)).toBe(
			`${THEME_COOKIE}=dark; Path=/; Max-Age=31536000; SameSite=Lax`
		);
		expect(themeCookie('dark', true)).toMatch(/; Secure$/);
	});

	it('the theme attribute switches the tokens', () => {
		setTheme('light');
		expect(background()).toBe('oklch(1 0 0)');
		setTheme('dark');
		expect(background()).toBe('oklch(0.145 0 0)');
	});

	it('a resolved dark switches the tokens without a dark choice', () => {
		document.documentElement.dataset.theme = 'auto';
		document.documentElement.dataset.resolved = 'dark';
		expect(background()).toBe('oklch(0.145 0 0)');
	});
});

describe('theme resolution before first paint', () => {
	for (const device of ['light', 'dark'] as const) {
		for (const theme of THEMES) {
			const want = theme === 'auto' ? device : theme;
			it(`under a ${device} device, ${theme} resolves to ${want}`, async () => {
				await scheme(device);
				document.documentElement.dataset.theme = theme;
				runResolveScript();
				expect(document.documentElement.dataset.resolved).toBe(want);
				expect(resolvedTheme()).toBe(want);
			});
		}
	}

	it('a page without a theme attribute resolves as auto', async () => {
		await scheme('dark');
		runResolveScript();
		expect(document.documentElement.dataset.resolved).toBe('dark');
		expect(resolvedTheme()).toBe('dark');
	});

	it('auto follows the device when its scheme changes, without a reload', async () => {
		await scheme('light');
		document.documentElement.dataset.theme = 'auto';
		runResolveScript();
		expect(document.documentElement.dataset.resolved).toBe('light');
		await scheme('dark');
		await expect.poll(() => document.documentElement.dataset.resolved).toBe('dark');
		expect(background()).toBe('oklch(0.145 0 0)');
		await scheme('light');
		await expect.poll(() => document.documentElement.dataset.resolved).toBe('light');
	});

	it('setTheme resolves at once, so a light choice on a dark device is light', async () => {
		await scheme('dark');
		document.documentElement.dataset.theme = 'auto';
		runResolveScript();
		setTheme('light');
		expect(document.documentElement.dataset.resolved).toBe('light');
		expect(background()).toBe('oklch(1 0 0)');
		setTheme('auto');
		expect(document.documentElement.dataset.resolved).toBe('dark');
	});

	it('setTheme fires a storage event in a second document, which follows the choice', async () => {
		const frame = document.createElement('iframe');
		const loaded = new Promise((resolve) =>
			frame.addEventListener('load', resolve, { once: true })
		);
		frame.srcdoc = '<!doctype html><html data-theme="light"><head></head><body></body></html>';
		document.body.append(frame);
		try {
			await loaded;
			const other = frame.contentDocument!;
			runResolveScript(other);
			expect(other.documentElement.dataset.resolved).toBe('light');
			const event = new Promise<StorageEvent>((resolve) =>
				frame.contentWindow!.addEventListener('storage', (e) => resolve(e as StorageEvent), {
					once: true
				})
			);
			setTheme('dark');
			const fired = await event;
			expect([fired.key, fired.newValue]).toEqual([THEME_COOKIE, 'dark']);
			await expect.poll(() => other.documentElement.dataset.theme).toBe('dark');
			expect(other.documentElement.dataset.resolved).toBe('dark');
		} finally {
			frame.remove();
		}
	});
});
