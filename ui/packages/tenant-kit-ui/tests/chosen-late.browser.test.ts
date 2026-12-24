import { page } from 'vitest/browser';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ActionResult } from '$app/forms';
import { kit } from './app/kit.svelte.js';
import ChosenHarness from './fixtures/ChosenHarness.svelte';
import { renderInMain } from './render.js';

beforeEach(() => kit.reset());

const save = page.getByRole('button', { name: 'Save' });
const chosen = page.getByTestId('chosen');

/** Sends the form, does `meanwhile` while it runs, and lets the answer refuse it in the words that were sent. */
async function refusedMeanwhile(meanwhile: () => Promise<void>, props = {}) {
	let answer!: () => void;
	kit.held = new Promise((resolve) => (answer = resolve));
	kit.result = {
		type: 'failure',
		status: 400,
		data: { kind: 'a', amount: '0.25' },
		location: '/users/new'
	} as ActionResult;
	await renderInMain(ChosenHarness, props);
	await save.click();
	await vi.waitFor(() => expect(kit.submissions).toHaveLength(1));
	await meanwhile();
	answer();
	await expect.element(save).not.toHaveAttribute('aria-busy');
	// What is put back is put back after the answer.
	await new Promise((resolve) => setTimeout(resolve, 60));
}

describe('what is chosen while a refused save runs', () => {
	it('a radio is what the page works with, not only what the browser shows', async () => {
		await refusedMeanwhile(async () => {
			await page.getByRole('radio', { name: 'Second' }).click();
			await expect.element(chosen).toHaveTextContent('b 2.5');
		});
		await expect.element(page.getByRole('radio', { name: 'Second' })).toBeChecked();
		await expect.element(chosen).toHaveTextContent('b 2.5');
		await expect.element(page.getByLabelText('Amount')).toHaveValue('2.5');
	});

	it('a value typed after it stays, also when it is the one that was sent', async () => {
		await refusedMeanwhile(async () => {
			await page.getByRole('radio', { name: 'Second' }).click();
			await page.getByLabelText('Amount').fill('0.25');
		});
		await expect.element(page.getByRole('radio', { name: 'Second' })).toBeChecked();
		await expect.element(page.getByLabelText('Amount')).toHaveValue('0.25');
		await expect.element(chosen).toHaveTextContent('b 0.25');
	});

	it('a box that the page follows with its own handler is told', async () => {
		await refusedMeanwhile(async () => {
			await page.getByRole('checkbox', { name: 'admin' }).click();
			await expect.element(chosen).toHaveTextContent('a 0.25 admin');
		});
		await expect.element(page.getByRole('checkbox', { name: 'admin' })).toBeChecked();
		await expect.element(chosen).toHaveTextContent('a 0.25 admin');
	});

	it('a form that sends itself on a change is not sent by it', async () => {
		await refusedMeanwhile(
			async () => {
				await page.getByRole('radio', { name: 'Second' }).click();
			},
			{ sendsItself: true }
		);
		await expect.element(chosen).toHaveTextContent('b 2.5');
		expect(kit.submissions).toHaveLength(1);
	});
});
