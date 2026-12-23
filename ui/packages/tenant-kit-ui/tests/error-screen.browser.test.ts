import { afterEach, describe, expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { ErrorScreen, SENTENCES } from '../src/lib/index.js';
import { expectNoAxeViolations } from './axe.js';

const online = (value: boolean) => vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(value);

afterEach(async () => {
	vi.restoreAllMocks();
	document.documentElement.style.fontSize = '';
	await page.viewport(414, 896);
});

describe('ErrorScreen (KIT-03)', () => {
	for (const status of [404, 403]) {
		it(`${status} is the one Not found page: it never says which, and leads home`, async () => {
			const screen = await render(ErrorScreen, {
				appName: 'reports',
				status,
				message: 'You do not have access to this',
				onRetry: () => {}
			});
			await expect
				.element(
					screen.getByRole('main').getByRole('heading', { level: 1, name: 'Page not found' })
				)
				.toBeVisible();
			await expect
				.element(screen.getByText('It may have moved, or you may not have access to it.'))
				.toBeVisible();
			await expect
				.element(screen.getByRole('link', { name: 'Go to the home page' }))
				.toHaveAttribute('href', '/');
			expect(screen.getByText('You do not have access to this').elements()).toEqual([]);
			expect(screen.getByRole('link').elements()).toHaveLength(1);
			expect(document.title).toBe('Page not found · reports');
			await expectNoAxeViolations();
		});
	}

	for (const status of [503, 504]) {
		it(`${status} says nothing of the session, which nobody could check, and Try again loads the data again`, async () => {
			const onRetry = vi.fn();
			const screen = await render(ErrorScreen, { appName: 'reports', status, onRetry });
			await expect
				.element(screen.getByRole('heading', { level: 1, name: "Can't reach the server" }))
				.toBeVisible();
			await expect
				.element(screen.getByText('Try again in a moment.', { exact: true }))
				.toBeVisible();
			await screen.getByRole('link', { name: 'Try again' }).click();
			expect(onRetry).toHaveBeenCalledOnce();
			expect(document.title).toBe("Can't reach the server · reports");
			await expectNoAxeViolations();
		});
	}

	it('any other status has the message it came with, and one that nobody worded the fixed sentence', async () => {
		const screen = await render(ErrorScreen, {
			appName: 'reports',
			status: 409,
			message: 'That is not possible for this account'
		});
		await expect
			.element(screen.getByRole('heading', { level: 1, name: 'Something went wrong' }))
			.toBeVisible();
		await expect.element(screen.getByText('That is not possible for this account')).toBeVisible();
		for (const [status, message] of [
			[500, undefined],
			[500, 'Internal Error'],
			// SvelteKit's words for what it refuses itself, and for an error() without a message.
			[400, 'Malformed URI'],
			[405, 'Method Not Allowed'],
			[409, 'Error: 409'],
			[413, 'Payload Too Large'],
			[415, 'Unsupported Media Type']
		] as const) {
			await screen.rerender({ status, message });
			await expect.element(screen.getByText(SENTENCES.serverError)).toBeVisible();
		}
		// Without onRetry the link opens the address again, past the router.
		const again = screen.getByRole('link', { name: 'Try again' });
		await expect.element(again).toHaveAttribute('href', location.pathname + location.search);
		await expect.element(again).toHaveAttribute('data-sveltekit-reload');
	});

	it('without a connection it says so whatever the status, lists what still works, and looks again after Try again', async () => {
		online(false);
		const onRetry = vi.fn(async () => void online(true));
		const screen = await render(ErrorScreen, {
			appName: 'reports',
			status: 500,
			message: 'Internal Error',
			onRetry,
			entries: [
				{ href: '/offline/sync', label: 'Sync' },
				{ href: '/items', label: 'Items' }
			]
		});
		await expect
			.element(screen.getByRole('heading', { level: 1, name: 'No connection' }))
			.toBeVisible();
		await expect.element(screen.getByText("Try again when you're back online.")).toBeVisible();
		const list = screen.getByRole('navigation', { name: 'Available offline' });
		await expect
			.element(list.getByRole('link', { name: 'Items' }))
			.toHaveAttribute('href', '/items');
		for (const link of list.getByRole('link').elements()) {
			expect(link.getBoundingClientRect().height).toBeGreaterThanOrEqual(48);
		}
		await expectNoAxeViolations();
		await screen.getByRole('link', { name: 'Try again' }).click();
		await expect
			.element(screen.getByRole('heading', { level: 1, name: 'Something went wrong' }))
			.toBeVisible();
		await expect.element(list).not.toBeInTheDocument();
	});

	it('is one centred card, and at 390 px and 200 % text nothing scrolls sideways', async () => {
		await page.viewport(1280, 800);
		await render(ErrorScreen, { appName: 'reports', status: 404 });
		const card = document.querySelector('[data-slot="card"]')!.getBoundingClientRect();
		expect(card.width).toBe(400);
		expect((card.left + card.right) / 2).toBeCloseTo(640, 0);
		expect((card.top + card.bottom) / 2).toBeCloseTo(400, 0);
		await page.viewport(390, 844);
		document.documentElement.style.fontSize = '200%';
		expect(document.documentElement.scrollWidth).toBe(390);
	});
});
