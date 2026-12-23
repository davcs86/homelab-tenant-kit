import { beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { page } from 'vitest/browser';
import type { ActionResult, SubmitFunction } from '$app/forms';
import { once, toast } from '../src/lib/index.js';
import { kit } from './app/kit.svelte.js';
import DrawerHarness from './fixtures/DrawerHarness.svelte';
import { renderInMain } from './render.js';

const REFUSED: ActionResult = {
	type: 'failure',
	status: 400,
	data: { message: 'Taken' },
	location: ''
};

/** Holds the answers back until the returned function is called. */
function hold(): () => void {
	let answer!: () => void;
	kit.held = new Promise((resolve) => (answer = resolve));
	return answer;
}

beforeEach(() => {
	kit.reset();
	toast.dismiss();
});

describe('a form is sent once (KIT-61)', () => {
	it('a second tap on Save sends nothing, and the button is busy with its label and its focus', async () => {
		kit.result = REFUSED;
		const answer = hold();
		const screen = await renderInMain(DrawerHarness, {});
		await screen.getByRole('link', { name: 'Add user' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		const save = sheet.getByRole('button', { name: 'Add user' });
		await save.click();
		await expect.element(save).toHaveAttribute('aria-busy', 'true');
		await expect.element(save).toHaveAttribute('aria-disabled', 'true');
		await expect.element(save).toHaveTextContent('Add user');
		expect((save.element() as HTMLButtonElement).disabled).toBe(false);
		await expect.element(save).toHaveFocus();
		// A second tap lands on the button, not on the sheet behind it, which would take the focus.
		await save.click({ force: true });
		await expect.element(save).toHaveFocus();
		(save.element() as HTMLButtonElement).form!.requestSubmit();
		await new Promise((r) => setTimeout(r, 50));
		expect(kit.submissions).toHaveLength(1);

		// The answer ends it: the same button sends again.
		answer();
		await expect.element(sheet.getByText('Answer: Taken')).toBeVisible();
		await expect.element(save).not.toHaveAttribute('aria-busy');
		await expect.element(save).not.toHaveAttribute('aria-disabled');
		await save.click();
		await vi.waitFor(() => expect(kit.submissions).toHaveLength(2));
	});

	type Input = Parameters<SubmitFunction>[0];

	/** One submission of form, as SvelteKit makes it. */
	function submission(form: HTMLFormElement): Input & { cancelled: boolean } {
		const input = {
			action: new URL(form.action),
			formData: new FormData(form),
			formElement: form,
			controller: new AbortController(),
			submitter: form.querySelector('button'),
			cancelled: false,
			cancel: () => void (input.cancelled = true)
		};
		return input;
	}

	function aForm(): HTMLFormElement {
		const form = document.body.appendChild(document.createElement('form'));
		form.append(document.createElement('button'));
		onTestFinished(() => form.remove());
		return form;
	}

	it('ends when the submit is cancelled, aborted or throws, for which SvelteKit calls nothing back', async () => {
		const form = aForm();
		const button = form.querySelector('button')!;
		const sent = async () => {
			const next = submission(form);
			await once(() => {})(next);
			next.controller.abort();
			return !next.cancelled;
		};

		const cancelled = submission(form);
		await once((input) => input.cancel())(cancelled);
		expect(cancelled.cancelled).toBe(true);
		expect(button.hasAttribute('aria-busy')).toBe(false);
		expect(await sent()).toBe(true);

		const aborted = submission(form);
		await once(() => {})(aborted);
		expect(button.getAttribute('aria-busy')).toBe('true');
		const second = submission(form);
		await once(() => {})(second);
		expect(second.cancelled).toBe(true);
		aborted.controller.abort();
		expect(button.hasAttribute('aria-busy')).toBe(false);
		expect(await sent()).toBe(true);

		await expect(
			once(() => {
				throw new Error('a page of its own');
			})(submission(form))
		).rejects.toThrow('a page of its own');
		expect(await sent()).toBe(true);
	});

	it('a guard inside another lets the same submission through, and only the outer one ends it', async () => {
		const form = aForm();
		const button = form.querySelector('button')!;
		const inner = vi.fn<SubmitFunction>();
		const own = vi.fn();
		// A page's own submit around savedAs: it does not pass the answer on.
		const guarded = once(async (input) => {
			await once(inner)(input);
			return own;
		});
		const first = submission(form);
		const after = (await guarded(first))!;
		expect(first.cancelled).toBe(false);
		expect(inner).toHaveBeenCalledOnce();
		expect(button.getAttribute('aria-busy')).toBe('true');
		await after({ result: REFUSED } as Parameters<typeof after>[0]);
		expect(own).toHaveBeenCalledOnce();
		expect(button.hasAttribute('aria-busy')).toBe(false);
	});

	it('a submit function that returns nothing keeps what enhance does by itself', async () => {
		const form = aForm();
		const update = vi.fn(async () => {});
		const after = (await once(() => {})(submission(form)))!;
		await after({ update, result: REFUSED } as unknown as Parameters<typeof after>[0]);
		expect(update).toHaveBeenCalledOnce();
	});
});
