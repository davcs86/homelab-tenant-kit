import { page } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ActionResult } from '$app/forms';
import { kit } from './app/kit.svelte.js';
import LongFormHarness from './fixtures/LongFormHarness.svelte';
import { renderInMain, settled } from './render.js';

const FAILED = { type: 'error', status: 500, error: { message: 'x' } } as ActionResult;
const box = (el: Element) => el.getBoundingClientRect();
const frame = () => new Promise((resolve) => requestAnimationFrame(resolve));

beforeEach(() => {
	kit.reset();
	kit.result = FAILED;
	vi.stubGlobal('fetch', async () => new Response(null, { status: 401 }));
});
afterEach(async () => {
	vi.unstubAllGlobals();
	await page.viewport(414, 896);
});

for (const sheet of [true, false])
	describe(`a failed save in a long ${sheet ? 'sheet' : 'page'} (KIT-64)`, () => {
		async function open() {
			await page.viewport(390, 700);
			await renderInMain(LongFormHarness, { sheet });
			const save = page.getByRole('button', { name: 'Save' }).element() as HTMLElement;
			const scroller = (
				sheet ? save.closest('[data-slot="sheet-content"]') : document.scrollingElement
			) as HTMLElement;
			await settled(scroller);
			// Not at the very end, where the browser would hold the button by itself.
			scroller.scrollTop = scroller.scrollHeight - scroller.clientHeight - 40;
			await frame();
			return { save, scroller };
		}
		const alert = () => page.getByRole('alert').element();
		async function press(save: HTMLElement, times: number) {
			save.focus({ preventScroll: true });
			save.click();
			await vi.waitFor(() => expect(kit.submissions).toHaveLength(times));
			await expect.element(page.getByRole('alert')).toBeInTheDocument();
			await frame();
			await frame();
		}

		it('is told where it is seen, and Save stays under the finger with the focus', async () => {
			const { save, scroller } = await open();
			for (const times of [1, 2, 3]) {
				const before = box(save).top;
				await press(save, times);
				expect(Math.abs(box(save).top - before)).toBeLessThanOrEqual(1);
				expect(document.activeElement).toBe(save);
				// At the top of what scrolls, with no gap for the form to show in.
				const edge = sheet ? box(scroller).top + scroller.clientTop : 0;
				expect(Math.abs(box(alert()).top - edge)).toBeLessThanOrEqual(1);
				const middle = box(alert());
				const seen = document.elementFromPoint(
					middle.left + middle.width / 2,
					middle.top + middle.height / 2
				);
				expect(alert().contains(seen)).toBe(true);
			}
			expect(getComputedStyle(alert()).backgroundColor).not.toMatch(/\/|rgba|transparent/);
			expect(scroller.style.overflowAnchor).toBe('');
		});

		it('covers no focused field while it stands', async () => {
			const { save, scroller } = await open();
			await press(save, 1);
			const field = page.getByRole('textbox', { name: 'Field 3', exact: true }).element();
			// Under the alert, where a browser takes it for seen and would not scroll to it.
			scroller.scrollTop += box(field).top - box(alert()).top - 4;
			await frame();
			expect(box(field).top).toBeLessThan(box(alert()).bottom - 20);
			(field as HTMLElement).focus();
			await frame();
			expect(box(field).top).toBeGreaterThanOrEqual(box(alert()).bottom - 1);
			// The next submit takes the alert and its room away.
			kit.result = { type: 'failure', status: 400, data: {}, location: '/' } as ActionResult;
			save.click();
			await expect.element(page.getByRole('alert')).not.toBeInTheDocument();
			expect(getComputedStyle(scroller).scrollPaddingTop).toBe('auto');
		});
	});
