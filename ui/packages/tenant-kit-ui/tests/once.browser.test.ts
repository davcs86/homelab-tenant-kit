import { beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import type { ActionResult, SubmitFunction } from '$app/forms';
import { once, savedAs, SENTENCES, toast } from '../src/lib/index.js';
import { enhance, kit, page as appPage } from './app/kit.svelte.js';
import SettingsCard from './fixtures/card/SettingsCard.svelte';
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

describe("a submit function of the app's own that calls savedAs inside, as v1.6.0 let it", () => {
	const LOST = { type: 'error', error: { status: 500, message: '' } } as ActionResult;
	const card = async (action?: string) => {
		const screen = await renderInMain(SettingsCard, { action });
		return screen.getByRole('button', { name: 'Save' });
	};
	const free = async (save: Awaited<ReturnType<typeof card>>) => {
		await vi.waitFor(
			() => {
				const { ariaBusy, ariaDisabled } = save.element();
				expect([ariaBusy, ariaDisabled]).not.toContain('true');
			},
			{ timeout: 2500 }
		);
	};

	for (const [what, result, told, action] of [
		[
			'stored',
			{ type: 'success', status: 200, data: { saved: true }, location: '' },
			'Wheel saved'
		],
		[
			'refused',
			{ type: 'failure', status: 400, data: { refused: 'Too large' }, location: '' },
			'Too large'
		],
		// Nothing listens there, so the browser reports a request that failed.
		['without an answer', LOST, SENTENCES.noAnswer, 'http://127.0.0.1:9/items?/wheel']
	] as [string, ActionResult, string, string?][]) {
		it(`${what}: the next save goes out at once, and the button is free`, async () => {
			kit.requests = true;
			kit.result = result;
			const save = await card(action);
			await save.click();
			await expect.element(page.getByText(told)).toBeVisible();
			await page.getByRole('textbox').click();
			for (const times of [2, 3]) {
				await userEvent.keyboard('{Enter}');
				await vi.waitFor(() => expect(kit.submissions).toHaveLength(times));
				await vi.waitFor(() => expect(save.element().ariaBusy).toBe('false'));
			}
			await free(save);
		});
	}

	it('a second submit is dropped while the first request runs', async () => {
		kit.requests = true;
		const answer = hold();
		const form = document.body.appendChild(document.createElement('form'));
		onTestFinished(() => form.remove());
		// No guard of its own, and it passes no answer on.
		const { destroy } = enhance(form, (input) => {
			void savedAs('Ride renamed')(input);
			return async () => {};
		});
		onTestFinished(destroy);
		form.requestSubmit();
		form.requestSubmit();
		await new Promise((r) => setTimeout(r, 50));
		expect(kit.submissions).toHaveLength(1);
		answer();
		await vi.waitFor(() => {
			form.requestSubmit();
			expect(kit.submissions.length).toBeGreaterThan(1);
		});
	});

	/** SvelteKit still reads an answer for `ms` after the browser has reported the end of its request. */
	const readFor = (ms: number) => {
		const real = window.fetch;
		vi.stubGlobal('fetch', async (...request: Parameters<typeof fetch>) => {
			const text = await (await real(...request)).text();
			await new Promise((r) => setTimeout(r, ms));
			return new Response(text);
		});
		onTestFinished(() => void vi.unstubAllGlobals());
	};
	const sendBy = (submit: SubmitFunction) => {
		const form = document.body.appendChild(document.createElement('form'));
		onTestFinished(() => form.remove());
		onTestFinished(enhance(form, submit).destroy);
		return form;
	};

	it('a submit at every moment until the answer is taken, and while the list loads, sends nothing', async () => {
		kit.requests = true;
		readFor(60);
		let loaded!: () => void;
		kit.loading = new Promise((resolve) => (loaded = resolve));
		const form = sendBy(savedAs('Saved'));
		for (let after = 0; after < 5; after += kit.refreshes) {
			form.requestSubmit();
			await new Promise((r) => setTimeout(r));
		}
		expect(kit.submissions).toHaveLength(1);
		loaded();
		await vi.waitFor(() => {
			form.requestSubmit();
			expect(kit.submissions).toHaveLength(2);
		});
	});

	it('of the submits after an answer that nobody takes one is sent, once that is certain', async () => {
		kit.requests = true;
		const answered = vi.fn();
		const form = sendBy(async (input) => {
			await savedAs('Saved')(input);
			return async () => answered();
		});
		form.requestSubmit();
		await vi.waitFor(() => expect(answered).toHaveBeenCalledOnce());
		for (let i = 0; i < 3; i++) form.requestSubmit();
		await new Promise((r) => setTimeout(r, 300));
		expect(kit.submissions).toHaveLength(1);
		form.requestSubmit();
		await vi.waitFor(() => expect(answered).toHaveBeenCalledTimes(2), { timeout: 2500 });
		expect(kit.submissions).toHaveLength(2);
	});

	it('Enter 60 ms after each answer goes through, marked, and a third save without an answer is told', async () => {
		kit.requests = true;
		kit.result = { type: 'success', status: 200, data: { saved: true }, location: '' };
		appPage.data = { tenantkitPerson: 'p-0' };
		onTestFinished(() => void (appPage.data = {}));
		// Each load of the page brings another mark of the same person.
		kit.loaded = () => (appPage.data = { tenantkitPerson: `p-${kit.refreshes}` });
		const save = await card();
		await page.getByRole('textbox').click();
		for (const times of [1, 2, 3]) {
			if (times === 3) kit.result = LOST;
			await userEvent.keyboard('{Enter}');
			await vi.waitFor(() => expect(kit.submissions).toHaveLength(times));
			if (times === 3) break;
			await vi.waitFor(() => expect(save.element().ariaBusy).toBe('false'), { interval: 5 });
			await new Promise((r) => setTimeout(r, 60));
		}
		expect(kit.queries).toEqual([0, 1, 2].map((n) => `?/wheel&tk-person=p-${n}`));
		await expect.element(page.getByText(SENTENCES.noAnswer)).toBeVisible();
		await free(save);
	});

	it('a save that runs on while the page loads another mark is known to have ended', async () => {
		kit.requests = true;
		kit.result = { type: 'success', status: 200, data: { saved: true }, location: '' };
		appPage.data = { tenantkitPerson: 'before' };
		onTestFinished(() => void (appPage.data = {}));
		const save = await card();
		await save.click();
		await expect.element(page.getByText('Wheel saved')).toBeVisible();
		await page.getByRole('textbox').click();
		// The address is the one of the moment it goes out, and the answer is slow.
		let answer!: () => void;
		const held = new Promise<void>((resolve) => (answer = resolve));
		const real = window.fetch;
		vi.stubGlobal('fetch', async (action: URL, init: RequestInit) => {
			const { href } = action;
			await held;
			return real(href, init);
		});
		onTestFinished(() => void vi.unstubAllGlobals());
		await userEvent.keyboard('{Enter}');
		await vi.waitFor(() => expect(kit.submissions).toHaveLength(2));
		appPage.data = { tenantkitPerson: 'after' };
		await new Promise((r) => setTimeout(r, 1300));
		answer();
		await free(save);
	});

	it('a callback that has started keeps the guard until it ends, however long the list loads', async () => {
		kit.requests = true;
		let loaded!: () => void;
		kit.loading = new Promise((resolve) => (loaded = resolve));
		const form = document.body.appendChild(document.createElement('form'));
		onTestFinished(() => form.remove());
		const { destroy } = enhance(
			form,
			once(() => {})
		);
		onTestFinished(destroy);
		form.requestSubmit();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await new Promise((r) => setTimeout(r, 1300));
		form.requestSubmit();
		await new Promise((r) => setTimeout(r, 50));
		expect(kit.submissions).toHaveLength(1);
		loaded();
		await vi.waitFor(() => {
			form.requestSubmit();
			expect(kit.submissions).toHaveLength(2);
		});
	});

	it('in a browser that does not report a request that failed, the form is free after 30 s', async () => {
		vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
		onTestFinished(() => void vi.useRealTimers());
		vi.stubGlobal(
			'PerformanceObserver',
			class {
				observe() {}
				disconnect() {}
				takeRecords = () => [];
			}
		);
		onTestFinished(() => void vi.unstubAllGlobals());
		const form = aForm();
		const button = form.querySelector('button')!;
		const first = submission(form);
		await savedAs('Saved')(first);
		await vi.advanceTimersByTimeAsync(29_000);
		const second = submission(form);
		void savedAs('Saved')(second);
		expect([second.cancelled, button.ariaBusy]).toEqual([true, 'true']);
		await vi.advanceTimersByTimeAsync(1_100);
		expect([button.ariaBusy, button.ariaDisabled]).toEqual([null, null]);
		const third = submission(form);
		void savedAs('Saved')(third);
		expect(third.cancelled).toBe(false);
		third.controller.abort();
	});
});
