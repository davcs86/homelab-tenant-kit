import { beforeEach, describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import type { ActionResult } from '$app/forms';
import { DevicesSection, toast, Toaster, type DevicesSectionProps } from '../src/lib/index.js';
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

beforeEach(async () => {
	kit.reset();
	toast.dismiss();
	await render(Toaster);
});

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
		expect(kit.submissions).toEqual([{ id: 'laptop', name: 'Firefox on Linux' }]);
		await expect.element(row('Firefox on Linux')).not.toBeInTheDocument();
		// The button is gone with its row: the focus stays in the list.
		await expect.element(page.getByRole('list', { name: 'Signed-in devices' })).toHaveFocus();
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
			expect(kit.submissions).toEqual([]);

			// A second tap within half a second answers nothing (COMPONENTS §14).
			await new Promise((r) => setTimeout(r, 600));
			await all.click();
			await new Promise((r) => setTimeout(r, 600));
			await dialog.getByRole('button', { name: answer }).click();
			await expect.element(page.getByText('Signed out of all other devices')).toBeVisible();
			expect(kit.submissions).toEqual([{ confirmed: 'yes' }]);
			await expect.element(dialog).not.toBeInTheDocument();
			await expect.element(page.getByText('No other devices are signed in.')).toBeVisible();
			await expect.element(all).not.toBeInTheDocument();
			await expect.element(page.getByRole('list', { name: 'Signed-in devices' })).toHaveFocus();
		});
	}

	it('a refusal is said where the person asked, and nothing is said to be done', async () => {
		const message = 'Something went wrong on our side. Try again in a moment.';
		kit.result = { type: 'failure', status: 503, data: { message }, location: '' } as ActionResult;
		await show([HERE, LAPTOP]);
		await page.getByRole('button', { name: /^Sign out Firefox on Linux/ }).click();
		await expect.element(page.getByRole('alert').getByText(message)).toBeVisible();
		await page.getByRole('button', { name: 'Sign out all other devices' }).click();
		// The first answer's words are not those of the question.
		const dialog = page.getByRole('alertdialog');
		await expect.element(dialog.getByText(message)).not.toBeInTheDocument();
		await new Promise((r) => setTimeout(r, 600));
		await dialog.getByRole('button', { name: 'Sign out 1 device' }).click();
		await expect.element(dialog.getByText(message)).toBeVisible();
		await expect.element(page.getByText(/^Signed out/)).not.toBeInTheDocument();
	});

	it('without a connection it says so, and an answer that the session ended offers Sign in', async () => {
		await show([HERE, LAPTOP]);
		const button = page.getByRole('button', { name: /^Sign out Firefox on Linux/ });
		vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(false);
		kit.result = { type: 'error', error: { status: 500, message: '' } } as ActionResult;
		await button.click();
		await expect.element(page.getByRole('alert').getByText(/No connection/)).toBeVisible();
		kit.result = { type: 'redirect', status: 303, location: '/login' };
		await button.click();
		await expect
			.element(page.getByRole('alert').getByRole('link', { name: 'Sign in' }))
			.toBeVisible();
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
