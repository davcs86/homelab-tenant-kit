import { page } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createRawSnippet } from 'svelte';
import type { ActionResult } from '$app/forms';
import { AccountScreen, SENTENCES } from '../src/lib/index.js';
import { kit } from './app/kit.svelte.js';
import LongFormHarness from './fixtures/LongFormHarness.svelte';
import { renderInMain, settled } from './render.js';

const FAILED = { type: 'error', status: 500, error: { message: 'x' } } as ActionResult;
const FAILED_WORDS = `Couldn't save. ${SENTENCES.notSavedServerError}`;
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
		async function open(width = 390, height = 700) {
			await page.viewport(width, height);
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
		/** The one alert, which a finger can touch where the person looks. */
		function inView() {
			expect(page.getByRole('alert').elements()).toHaveLength(1);
			const { left, top, width, height } = box(alert());
			const seen = document.elementFromPoint(left + width / 2, top + height / 2);
			expect(alert().contains(seen)).toBe(true);
		}
		const answer = (status: number, data: Record<string, unknown>) =>
			({ type: 'failure', status, data, location: '/' }) as ActionResult;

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
				inView();
			}
			expect(getComputedStyle(alert()).backgroundColor).not.toMatch(/\/|rgba|transparent/);
			expect(scroller.style.overflowAnchor).toBe('');
		});

		for (const [status, message, told] of [
			[503, SENTENCES.serverError, `Couldn't save. ${SENTENCES.notSavedServerError}`],
			[504, SENTENCES.noAnswer, SENTENCES.noAnswer],
			[429, SENTENCES.tooManyAttempts, `Couldn't save. ${SENTENCES.tooManyAttempts}`],
			[403, 'You do not have access to this', "Couldn't save. You do not have access to this"]
		] as const)
			it(`an action's fail(${status}) is told there too, on a phone on its side`, async () => {
				const { save } = await open(844, 390);
				kit.result = answer(status, { message });
				for (const times of [1, 2]) {
					await press(save, times);
					inView();
					await expect.element(page.getByRole('alert')).toHaveTextContent(told);
					expect(document.activeElement).toBe(save);
				}
			});

		it('shows one alert, the newest: a failure takes the place of an older refusal', async () => {
			const { save } = await open(844, 390);
			const summary = () => page.getByRole('alert', { name: 'Check the fields with a message.' });
			kit.result = answer(400, { errors: [{ field: 'field-1', message: 'Enter a name' }] });
			await press(save, 1);
			await expect.element(summary()).toBeVisible();
			kit.result = FAILED;
			await press(save, 2);
			inView();
			await expect.element(page.getByRole('alert')).toHaveTextContent(FAILED_WORDS);
			kit.result = answer(400, { errors: [{ field: 'field-1', message: 'Enter a name' }] });
			await press(save, 3);
			await expect.element(summary()).toBeVisible();
			expect(page.getByRole('alert').elements()).toHaveLength(1);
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

describe('a refusal the server drew into the page, before JavaScript ran', () => {
	it('stands above the form until the next submit', async () => {
		const drawn = { message: 'That is not possible for this account' };
		await renderInMain(LongFormHarness, { sheet: false, answer: drawn });
		await expect.element(page.getByRole('alert')).toHaveTextContent(drawn.message);
		kit.result = FAILED;
		await page.getByRole('button', { name: 'Save' }).click();
		await expect.element(page.getByRole('alert')).toHaveTextContent(FAILED_WORDS);
		expect(page.getByRole('alert').elements()).toHaveLength(1);
	});
});

it('Change password tells a failure where it is seen, and keeps the focus on its button', async () => {
	await page.viewport(844, 390);
	const change = vi.fn();
	const screen = await renderInMain(AccountScreen, {
		user: { username: 'sam', roles: [] },
		onChangePassword: change,
		// The app's own section under it, so the button can be scrolled up.
		main: createRawSnippet(() => ({ render: () => '<p style="height: 400px">Section</p>' }))
	});
	for (const [label, value] of [
		['Current password', 'old-password-123'],
		['New password', 'a-new-password-1'],
		['Repeat the new password', 'a-new-password-1']
	])
		await screen.getByLabelText(label, { exact: true }).fill(value);
	const button = screen.getByRole('button', { name: 'Change password' });
	document.documentElement.scrollTop += box(button.element()).top - 200;
	for (const error of [SENTENCES.serverError, SENTENCES.offline]) {
		await button.click();
		await screen.rerender({ busy: true, error: undefined });
		await frame();
		await frame();
		await screen.rerender({ busy: false, error });
		await frame();
		await expect.element(page.getByRole('alert')).toHaveTextContent(error);
		const { left, top, width, height } = box(page.getByRole('alert').element());
		const seen = document.elementFromPoint(left + width / 2, top + height / 2);
		expect(page.getByRole('alert').element().contains(seen)).toBe(true);
		expect(document.activeElement).toBe(button.element());
	}
	expect(change).toHaveBeenCalledTimes(2);
});
