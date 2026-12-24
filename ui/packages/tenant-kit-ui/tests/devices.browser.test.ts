import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import {
	DevicesSection,
	SENTENCES,
	toast,
	Toaster,
	type DevicesSectionProps
} from '../src/lib/index.js';
import { kit } from './app/kit.svelte.js';
import { expectNoAxeViolations } from './axe.js';
import { renderInMain } from './render.js';

type Device = NonNullable<DevicesSectionProps['data']['devices']>[number];

const HOUR = 3_600_000;
const ago = (hours: number) => new Date(Date.now() - hours * HOUR).toISOString();
const device = (over: Partial<Device> & { id: string }): Device => ({
	label: 'Firefox on Linux',
	current: false,
	createdAt: ago(48),
	lastSeenAt: ago(3),
	...over
});
const HERE = device({ id: 'here', label: 'Chrome on Android', current: true, lastSeenAt: ago(0) });
const LAPTOP = device({ id: 'laptop' });
const TABLET = device({ id: 'tablet', label: '', createdAt: ago(1), lastSeenAt: ago(1) });

const show = (devices: Device[] | null, form?: DevicesSectionProps['form']) =>
	renderInMain(DevicesSection, { data: { devices }, form });
const row = (name: string) =>
	page.getByRole('list', { name: 'Signed-in devices' }).getByRole('listitem').filter({
		hasText: name
	});

let posts: { address: string; data: unknown }[];
type Answer = { type: string; status: number; [part: string]: unknown };
/** The action's answer, or an error for none. */
let answer: Answer | Error;

beforeEach(async () => {
	kit.reset();
	toast.dismiss();
	// So a click at the place of the last test's is no double tap.
	document.body.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1 }));
	posts = [];
	answer = { type: 'success', status: 200 };
	vi.stubGlobal('fetch', async (address: string, init?: RequestInit) => {
		if (init?.method !== 'POST') return Response.json({ type: 'data', nodes: [] });
		posts.push({ address, data: Object.fromEntries(init.body as FormData) });
		if (answer instanceof Error) throw answer;
		// As SvelteKit answers: a refusal or an error with its status.
		const refused = answer.type === 'failure' || answer.type === 'error';
		return Response.json(answer, { status: refused ? answer.status : 200 });
	});
	await render(Toaster);
});
afterEach(() => vi.unstubAllGlobals());

describe('DevicesSection (KIT-63)', () => {
	it('names each device, marks this one, and says when the others were last used', async () => {
		await show([HERE, LAPTOP, TABLET]);
		await expect
			.element(
				page.getByText(
					'Each row is a device or browser where you’re signed in. Signing one out ends that session only.'
				)
			)
			.toBeVisible();
		await expect.element(row('Chrome on Android').getByText('This device')).toBeVisible();
		await expect.element(row('Chrome on Android').getByText('Active now')).toBeVisible();
		await expect.element(row('Chrome on Android').getByRole('button')).not.toBeInTheDocument();
		await expect
			.element(row('Firefox on Linux').getByText('Last active 3 hours ago'))
			.toBeVisible();
		// The API moves last_seen_at only for a session that slides: equal to created_at it says no more than that.
		await expect.element(row('Another device').getByText('Signed in 1 hour ago')).toBeVisible();
		await expect
			.element(
				page.getByRole('button', { name: 'Sign out Firefox on Linux, last active 3 hours ago' })
			)
			.toBeVisible();
		await expectNoAxeViolations('component');
	});

	it('Sign out ends that session at once, says so in a toast and loads the list again', async () => {
		const screen = await show([HERE, LAPTOP, TABLET]);
		kit.loaded = () => void screen.rerender({ data: { devices: [HERE, TABLET] } });
		const button = page.getByRole('button', { name: /^Sign out Firefox on Linux/ });
		const form = (button.element() as HTMLButtonElement).form!;
		expect(form.getAttribute('action')).toBe('?/devices.signout');
		await button.click();
		await expect.element(page.getByText('Signed out Firefox on Linux')).toBeVisible();
		expect(posts).toEqual([
			{ address: '?/devices.signout', data: { id: 'laptop', name: 'Firefox on Linux' } }
		]);
		await expect.element(row('Firefox on Linux')).not.toBeInTheDocument();
	});

	it('this device stands first, whenever the others signed in', async () => {
		await show([LAPTOP, TABLET, HERE]);
		const names = page.getByRole('list', { name: 'Signed-in devices' }).getByRole('listitem');
		await expect.element(names.nth(2)).toBeVisible();
		expect(names.elements().map((el) => el.querySelector('span span')!.textContent)).toEqual([
			'Chrome on Android',
			'Firefox on Linux',
			'Another device'
		]);
	});

	it('a double tap signs out one device: not the next one, whose row takes its place', async () => {
		const screen = await show([HERE, LAPTOP, TABLET]);
		kit.loaded = () => void screen.rerender({ data: { devices: [HERE, TABLET] } });
		const first = page.getByRole('button', { name: /^Sign out Firefox on Linux/ }).element();
		const { left, top } = first.getBoundingClientRect();
		const tap = () =>
			document.elementFromPoint(left + 10, top + 10)!.dispatchEvent(
				new MouseEvent('click', {
					bubbles: true,
					cancelable: true,
					detail: 1,
					clientX: left + 10,
					clientY: top + 10
				})
			);
		tap();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		await expect.element(row('Firefox on Linux')).not.toBeInTheDocument();
		const next = page.getByRole('button', { name: /^Sign out Another device/ });
		expect(document.elementFromPoint(left + 10, top + 10)!.closest('button')).toBe(next.element());
		await expect.element(next).toHaveAttribute('aria-disabled', 'false');
		tap();
		await new Promise((r) => setTimeout(r, 600));
		expect(posts).toHaveLength(1);
		tap();
		await vi.waitFor(() => expect(posts).toHaveLength(2));
	});

	it('the buttons wait for the new list, also after the answer', async () => {
		const screen = await show([HERE, LAPTOP, TABLET]);
		let come = () => {};
		kit.loading = new Promise((resolve) => (come = resolve));
		kit.loaded = () => void screen.rerender({ data: { devices: [HERE, TABLET] } });
		await page.getByRole('button', { name: /^Sign out Firefox on Linux/ }).click();
		await expect.element(page.getByText('Signed out Firefox on Linux')).toBeVisible();
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
		const next = page.getByRole('button', { name: /^Sign out Another device/ });
		await new Promise((r) => setTimeout(r, 100));
		await expect.element(next).toHaveAttribute('aria-disabled', 'true');
		(next.element() as HTMLElement).click();
		come();
		await expect.element(next).toHaveAttribute('aria-disabled', 'false');
		expect(posts).toHaveLength(1);
	});

	it('the question keeps to the list: its number follows, and it goes with the last other device', async () => {
		const message = 'Too many requests';
		answer = { type: 'failure', status: 400, data: { message } };
		const screen = await show([HERE, LAPTOP, TABLET]);
		await page.getByRole('button', { name: 'Sign out all other devices' }).click();
		const dialog = page.getByRole('alertdialog');
		await new Promise((r) => setTimeout(r, 600));
		// One of them was signed out before the refusal.
		kit.loaded = () => void screen.rerender({ data: { devices: [HERE, TABLET] } });
		await dialog.getByRole('button', { name: 'Sign out 2 devices' }).click();
		await expect.element(dialog.getByRole('button', { name: 'Sign out 1 device' })).toBeVisible();
		await expect
			.element(dialog.getByText(/^You’ll be signed out on 1 other device\./))
			.toBeVisible();
		await expect.element(dialog.getByText(message)).toBeVisible();
		kit.loaded = () => void screen.rerender({ data: { devices: [HERE] } });
		await dialog.getByRole('button', { name: 'Sign out 1 device' }).click();
		await expect.element(dialog).not.toBeInTheDocument();
		await expect.element(page.getByRole('alert').getByText(message)).toBeVisible();
	});

	for (const [n, others, consequence, answer] of [
		[2, [LAPTOP, TABLET], 'You’ll be signed out on 2 other devices.', 'Sign out 2 devices'],
		[1, [LAPTOP], 'You’ll be signed out on 1 other device.', 'Sign out 1 device']
	] as const) {
		it(`Sign out all other devices asks first, with the number: ${n}`, async () => {
			const screen = await show([HERE, ...others]);
			kit.loaded = () => void screen.rerender({ data: { devices: [HERE] } });
			const all = page.getByRole('button', { name: 'Sign out all other devices' });
			await all.click();
			const dialog = page.getByRole('alertdialog', { name: 'Sign out all other devices?' });
			await expect
				.element(dialog.getByText(`${consequence} This device stays signed in.`))
				.toBeVisible();
			await expectNoAxeViolations('component');
			await dialog.getByRole('button', { name: 'Cancel' }).click();
			await expect.element(dialog).not.toBeInTheDocument();
			await expect.element(all).toHaveFocus();
			expect(posts).toEqual([]);

			// A second tap within half a second answers nothing (COMPONENTS §14).
			await new Promise((r) => setTimeout(r, 600));
			await all.click();
			await new Promise((r) => setTimeout(r, 600));
			await dialog.getByRole('button', { name: answer }).click();
			await expect.element(page.getByText('Signed out of all other devices')).toBeVisible();
			expect(posts).toEqual([{ address: '?/devices.signout_others', data: { confirmed: 'yes' } }]);
			await expect.element(dialog).not.toBeInTheDocument();
			await expect.element(page.getByText('No other devices are signed in.')).toBeVisible();
			await expect.element(all).not.toBeInTheDocument();
		});
	}

	it('a second tap while it waits sends nothing, and the focus stays', async () => {
		let arrive = () => {};
		const held = new Promise<void>((resolve) => (arrive = resolve));
		const fetched = globalThis.fetch;
		vi.stubGlobal('fetch', async (...args: Parameters<typeof fetch>) => {
			const res = await fetched(...args);
			await held;
			return res;
		});
		await show([HERE, LAPTOP, TABLET]);
		const button = page.getByRole('button', { name: /^Sign out Firefox on Linux/ });
		await button.click();
		await expect.element(button).toHaveAttribute('aria-busy', 'true');
		await expect.element(button).toHaveFocus();
		for (const name of [/^Sign out Firefox on Linux/, /^Sign out Another device/])
			(page.getByRole('button', { name }).element() as HTMLElement).click();
		(page.getByRole('button', { name: /all other/ }).element() as HTMLElement).click();
		await expect.element(page.getByRole('alertdialog')).not.toBeInTheDocument();
		arrive();
		await expect.element(page.getByText('Signed out Firefox on Linux')).toBeVisible();
		expect(posts).toHaveLength(1);
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
	});

	it('a refusal is said where the person asked, and nothing is said to be done', async () => {
		const message = 'You do not have access to this';
		answer = { type: 'failure', status: 403, data: { message } };
		await show([HERE, LAPTOP]);
		await page.getByRole('button', { name: /^Sign out Firefox on Linux/ }).click();
		await expect.element(page.getByRole('alert').getByText(message)).toBeVisible();
		await page.getByRole('button', { name: 'Sign out all other devices' }).click();
		expect(kit.refreshes).toBe(0);
		// The first answer's words are not those of the question.
		const dialog = page.getByRole('alertdialog');
		await expect.element(dialog.getByText(message)).not.toBeInTheDocument();
		await new Promise((r) => setTimeout(r, 600));
		await dialog.getByRole('button', { name: 'Sign out 1 device' }).click();
		await expect.element(dialog.getByText(message)).toBeVisible();
		await expect.element(page.getByText(/^Signed out/)).not.toBeInTheDocument();
		// Some of them may be signed out by then.
		await vi.waitFor(() => expect(kit.refreshes).toBe(1));
	});

	for (const [name, given, words, loads] of [
		['a server that failed', { type: 'failure', status: 503 }, SENTENCES.serverError, false],
		[
			'an answer that was lost',
			{ type: 'failure', status: 504 },
			"No answer. We can't tell whether it worked.",
			true
		],
		[
			'an ended session',
			{ type: 'redirect', status: 303, location: '/login' },
			SENTENCES.sessionEnded,
			false
		],
		[
			'somebody else signed in',
			{ type: 'error', status: 409, error: { status: 409, message: SENTENCES.someoneElse } },
			SENTENCES.someoneElse,
			false
		]
	] as [string, Answer, string, boolean][])
		it(`says what became of it: ${name}`, async () => {
			answer = given;
			await show([HERE, LAPTOP]);
			await page.getByRole('button', { name: /^Sign out Firefox on Linux/ }).click();
			await expect.poll(() => page.getByRole('alert').query()?.textContent).toMatch(words);
			// Nothing was to be saved.
			expect(page.getByRole('alert').element().textContent).not.toMatch(/save/);
			if (loads) await vi.waitFor(() => expect(kit.refreshes).toBe(1));
			else expect(kit.refreshes).toBe(0);
		});

	it('without a connection it says so, and an ended session offers Sign in', async () => {
		await show([HERE, LAPTOP]);
		const button = page.getByRole('button', { name: /^Sign out Firefox on Linux/ });
		const line = vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(false);
		answer = new TypeError('Failed to fetch');
		await button.click();
		await expect.element(page.getByRole('alert').getByText(SENTENCES.offline)).toBeVisible();
		line.mockRestore();
		answer = { type: 'redirect', status: 303, location: '/login' };
		await button.click();
		await expect
			.element(page.getByRole('alert').getByRole('link', { name: 'Sign in' }))
			.toBeVisible();
	});

	it('somebody who has left the page is told in a toast', async () => {
		answer = { type: 'failure', status: 503 };
		let arrive = () => {};
		const held = new Promise<void>((resolve) => (arrive = resolve));
		const fetched = globalThis.fetch;
		vi.stubGlobal('fetch', async (...args: Parameters<typeof fetch>) => {
			await held;
			return fetched(...args);
		});
		const screen = await show([HERE, LAPTOP]);
		await page.getByRole('button', { name: /^Sign out Firefox on Linux/ }).click();
		await screen.unmount();
		arrive();
		await expect.element(page.getByRole('alert').getByText(SENTENCES.serverError)).toBeVisible();
	});

	it('with no other device it says so, and an unreadable list says that', async () => {
		const screen = await show([HERE]);
		await expect.element(page.getByText('No other devices are signed in.')).toBeVisible();
		await expect.element(page.getByRole('button')).not.toBeInTheDocument();
		await screen.rerender({ data: { devices: null } });
		await expect
			.element(page.getByText('The signed-in devices cannot be listed right now. Try again soon.'))
			.toBeVisible();
		await expect.element(page.getByRole('list')).not.toBeInTheDocument();
	});

	it('the page that answers a post without JavaScript asks, or says what was done or refused', async () => {
		const asked = await show([HERE, LAPTOP], { confirm: true });
		const group = page.getByRole('group', { name: 'Sign out all other devices?' });
		await expect
			.element(
				group.getByText('You’ll be signed out on 1 other device. This device stays signed in.')
			)
			.toBeVisible();
		await expect.element(group.getByRole('link', { name: 'Cancel' })).toHaveAttribute('href', '?');
		const yes = group
			.getByRole('button', { name: 'Sign out 1 device' })
			.element() as HTMLButtonElement;
		expect(yes.form!.getAttribute('action')).toBe('?/devices.signout_others');
		expect(Object.fromEntries(new FormData(yes.form!))).toEqual({ confirmed: 'yes' });
		await expectNoAxeViolations('component');
		await asked.unmount();

		const done = await show([HERE, LAPTOP], { signedOut: 'Safari on iPhone' });
		await expect.element(page.getByText('Signed out Safari on iPhone')).toBeVisible();
		await done.unmount();
		const all = await show([HERE], { signedOut: true });
		await expect.element(page.getByText('Signed out of all other devices')).toBeVisible();
		await all.unmount();
		await show([HERE, LAPTOP], { message: 'We cannot tell.' });
		await expect.element(page.getByRole('alert').getByText('We cannot tell.')).toBeVisible();
	});
});
