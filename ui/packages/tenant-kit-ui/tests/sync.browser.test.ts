import { describe, expect, it, onTestFinished, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { SyncSheet, SyncStatus } from '../src/lib/index.js';
import type { Entry, Outbox, OutboxStatus, Store, Unsent } from '../src/lib/offline/index.js';
import { expectNoAxeViolations } from './axe.js';
import { renderInMain, settled } from './render.js';

const idle: OutboxStatus = {
	state: 'idle',
	waiting: 0,
	refused: 0,
	stuck: 0,
	persisted: true,
	reloadNeeded: false
};

const unsent = (count: number): Unsent => ({
	count,
	sentence: 'A ride on this phone was not uploaded.',
	href: '/rides',
	link: 'Your rides'
});

const status = (over: Partial<OutboxStatus>): OutboxStatus => ({ ...idle, ...over });

describe('SyncStatus', () => {
	const cases: [string, Partial<OutboxStatus>, string][] = [
		['synced', {}, 'Synced'],
		['one waiting', { state: 'draining', waiting: 1 }, '1 waiting'],
		['several waiting', { state: 'backing_off', waiting: 3 }, '3 waiting'],
		['offline with entries', { state: 'offline', waiting: 2 }, 'Offline · 2 waiting'],
		['offline with nothing waiting', { state: 'offline' }, 'Synced'],
		['sign in', { state: 'sign_in', waiting: 2 }, 'Sign in to sync'],
		['refused', { refused: 2 }, '2 not accepted'],
		['stuck', { state: 'blocked', waiting: 4, stuck: 1 }, '1 not accepted'],
		['stuck and refused', { stuck: 1, refused: 2, waiting: 1 }, '3 not accepted'],
		['not accepted beats offline', { state: 'offline', waiting: 1, refused: 1 }, '1 not accepted'],
		['sign in beats not accepted', { state: 'sign_in', refused: 1 }, 'Sign in to sync'],
		['the rows that wait, not their parts', { waiting: 7, waitingRows: 2 }, '2 waiting'],
		['only something of the app’s own', { unsent: unsent(1) }, '1 not sent'],
		['something of the app’s own, offline', { state: 'offline', unsent: unsent(2) }, '2 not sent'],
		['what waits beats the app’s own', { waiting: 1, unsent: unsent(2) }, '1 waiting'],
		[
			'the rows not accepted, not their parts',
			{ refused: 6, refusedRows: 1, stuck: 4, stuckRows: 1 },
			'2 not accepted'
		]
	];

	for (const [name, over, word] of cases) {
		it(`says "${word}" with an icon (${name}) and passes axe`, async () => {
			const screen = await renderInMain(SyncStatus, {
				status: status(over),
				href: '/offline/sync'
			});
			const link = screen.getByRole('link', { name: word, exact: true });
			await expect.element(link).toBeVisible();
			const el = link.element() as HTMLElement;
			await expect.element(screen.getByRole('status')).toHaveTextContent(word);
			expect(el.textContent?.trim()).toBe(word);
			const icon = el.querySelector('svg');
			expect(icon, 'an icon').not.toBeNull();
			expect(icon!.getAttribute('aria-hidden')).toBe('true');
			expect(el.getAttribute('href')).toBe(word === 'Sign in to sync' ? '/login' : '/offline/sync');
			expect(el.getBoundingClientRect().height).toBeGreaterThanOrEqual(48);
			// Synced says nothing that a tap would change: it has no edge (KIT-53).
			const { borderTopWidth, borderTopColor } = getComputedStyle(el);
			const edge = borderTopWidth !== '0px' && borderTopColor !== 'rgba(0, 0, 0, 0)';
			expect(edge).toBe(word !== 'Synced');
			await expectNoAxeViolations('component');
		});
	}

	it('shows nothing in place of "Synced" while the layout still counts, and what is known at once', async () => {
		const screen = await renderInMain(SyncStatus, {
			status: status({ counting: true }),
			href: '/offline/sync'
		});
		await expect.element(screen.getByRole('status')).not.toBeInTheDocument();
		await screen.rerender({ status: status({ counting: true, waiting: 3 }) });
		await expect.element(screen.getByRole('link', { name: '3 waiting' })).toBeVisible();
		await screen.rerender({ status: status({ counting: false }) });
		await expect.element(screen.getByRole('link', { name: 'Synced' })).toBeVisible();
	});

	it('replaces the sign-in link with the tenant sentence when sign-in is deferred', async () => {
		const sentence = 'Sign in when you finish this ride.';
		const screen = await renderInMain(SyncStatus, {
			status: status({ state: 'sign_in', waiting: 2 }),
			href: '/offline/sync',
			deferSignIn: sentence
		});
		await expect.element(screen.getByText(sentence)).toBeVisible();
		await expect.element(screen.getByText('Sign in to sync')).toBeVisible();
		await expect.element(screen.getByRole('link')).not.toBeInTheDocument();
		const region = screen.getByRole('status').element().textContent;
		expect(region).toContain('Sign in to sync');
		expect(region).toContain(sentence);
		await expectNoAxeViolations('component');
	});

	it('with onopen a plain click opens the sheet in place of the link; any other click is the browser’s (KIT-54)', async () => {
		const onopen = vi.fn();
		const screen = await renderInMain(SyncStatus, {
			status: status({ waiting: 1 }),
			href: '/offline/sync',
			onopen
		});
		const el = screen.getByRole('link', { name: '1 waiting' }).element() as HTMLElement;
		expect(el.getAttribute('href')).toBe('/offline/sync');
		const click = (init: MouseEventInit = {}) => {
			const event = new MouseEvent('click', { bubbles: true, cancelable: true, ...init });
			// Whatever the status leaves to the browser goes nowhere in this test.
			let left = true;
			window.addEventListener(
				'click',
				(e) => {
					left = !e.defaultPrevented;
					e.preventDefault();
				},
				{ once: true }
			);
			el.dispatchEvent(event);
			return left;
		};
		expect(click()).toBe(false);
		expect(onopen).toHaveBeenCalledExactlyOnceWith();
		for (const init of [{ ctrlKey: true }, { metaKey: true }, { shiftKey: true }, { button: 1 }])
			expect(click(init), JSON.stringify(init)).toBe(true);
		expect(onopen).toHaveBeenCalledTimes(1);

		await screen.rerender({ status: status({ state: 'sign_in', waiting: 1 }) });
		await expect.element(screen.getByRole('link', { name: 'Sign in to sync' })).toBeVisible();
		expect(el.getAttribute('href')).toBe('/login');
		expect(click()).toBe(true);
		expect(onopen).toHaveBeenCalledTimes(1);
	});

	it('a deferred sign-in keeps the size and the place of the status, and its sentence is in the sheet (KIT-55)', async () => {
		const sentence = 'Sign in when you finish this ride.';
		const onopen = vi.fn();
		const props = { href: '/offline/sync', deferSignIn: sentence, onopen };
		const screen = await renderInMain(SyncStatus, { ...props, status: status({ waiting: 2 }) });
		const height = () =>
			screen.getByRole('status').element().firstElementChild!.getBoundingClientRect().height;
		await expect.element(screen.getByRole('link', { name: '2 waiting' })).toBeVisible();
		const before = height();
		await screen.rerender({ status: status({ state: 'sign_in', waiting: 2 }) });
		const button = screen.getByRole('button', { name: 'Sign in to sync' });
		await expect.element(button).toBeVisible();
		expect(height()).toBe(before);
		expect(button.element().querySelector('svg')).not.toBeNull();
		await expect.element(screen.getByText(sentence)).not.toBeInTheDocument();
		await expect.element(screen.getByRole('link')).not.toBeInTheDocument();
		await button.click();
		expect(onopen).toHaveBeenCalledExactlyOnceWith(sentence);
		await expectNoAxeViolations('component');
	});

	it('keeps its link in the other states when sign-in is deferred', async () => {
		const screen = await renderInMain(SyncStatus, {
			status: status({ waiting: 1 }),
			href: '/offline/sync',
			deferSignIn: 'Sign in later.'
		});
		await expect.element(screen.getByRole('link', { name: '1 waiting' })).toBeVisible();
		await expect.element(screen.getByText('Sign in later.')).not.toBeInTheDocument();
	});
});

const entry = (over: Partial<Entry> & { id: string }): Entry => ({
	userId: 'u1',
	method: 'acme.v1.Rides/Add',
	body: { secret: 'request-body-value' },
	createdAt: new Date(Date.now() - 5 * 60_000).toISOString(),
	state: 'waiting',
	attempts: 0,
	serverErrors: 0,
	...over
});

/** A store and an outbox over one list: `discard` and `retryStuck` change it and tell the status's listeners. */
function fakes(entries: Entry[], start: OutboxStatus = idle) {
	let current = start;
	const listeners = new Set<(s: OutboxStatus) => void>();
	const emit = (next: Partial<OutboxStatus> = {}) => {
		current = { ...current, ...next };
		listeners.forEach((l) => l(current));
	};
	const list = [...entries];
	const store = {
		entries: vi.fn(async () => [...list]),
		discard: vi.fn(async (f: { group?: string; ids?: string[]; states?: Entry['state'][] }) => {
			let n = 0;
			for (let i = list.length - 1; i >= 0; i--) {
				const e = list[i];
				if (
					(f.group === undefined || e.group === f.group) &&
					(f.ids === undefined || f.ids.includes(e.id)) &&
					(f.states === undefined || f.states.includes(e.state))
				) {
					list.splice(i, 1);
					n++;
				}
			}
			emit();
			return n;
		})
	} as unknown as Store;
	const outbox = {
		status: {
			subscribe(run: (s: OutboxStatus) => void) {
				listeners.add(run);
				run(current);
				return () => listeners.delete(run);
			}
		},
		retryStuck: vi.fn(async () => {}),
		kick: vi.fn(async () => {})
	} as unknown as Outbox;
	return { store, outbox, emit, list };
}

const names = { 'acme.v1.Rides/Add': 'Add a ride' };
const noop = () => {};

describe('SyncSheet', () => {
	it('lists waiting entries by display name and age, and a method without a name by its own, in words (KIT-27)', async () => {
		const { store, outbox } = fakes(
			[
				entry({ id: 'a' }),
				entry({
					id: 'b',
					method: '/acme.v1.Rides/ArchiveRide',
					createdAt: new Date().toISOString()
				})
			],
			status({ state: 'draining', waiting: 2 })
		);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await expect.element(sheet).toBeVisible();
		await expect.element(sheet.getByText('Add a ride')).toBeVisible();
		await expect.element(sheet.getByText('5 minutes ago')).toBeVisible();
		await expect.element(sheet.getByText('Archive ride', { exact: true })).toBeVisible();
		await expect.element(sheet.getByText(/acme\.v1/)).not.toBeInTheDocument();
		await expect.element(sheet.getByText('just now')).toBeVisible();
		await expect.element(sheet.getByText('Update ready')).not.toBeInTheDocument();
		await expect
			.element(sheet.getByText('The browser may remove unsent changes'))
			.not.toBeInTheDocument();
		await settled(sheet.element());
		await expectNoAxeViolations('component');
	});

	it('groups entries that share a group into one row, with no count of its parts (KIT-59)', async () => {
		const { store, outbox } = fakes(
			[
				entry({ id: 'a', group: 'ride-1' }),
				entry({ id: 'b', group: 'ride-1' }),
				entry({ id: 'c', group: 'ride-1' }),
				entry({ id: 'd', group: 'ride-2' }),
				entry({ id: 'e' })
			],
			status({ state: 'draining', waiting: 5 })
		);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await expect.element(sheet.getByText('Add a ride').first()).toBeVisible();
		expect(sheet.getByRole('listitem').elements()).toHaveLength(3);
		await expect.element(sheet.getByText(/changes$/)).not.toBeInTheDocument();
		await settled(sheet.element());
		await expectNoAxeViolations('component');
	});

	it('shows a refused entry with its sentence, Discard and Copy details; Discard asks first', async () => {
		const { store, outbox, list } = fakes(
			[
				entry({
					id: 'r1',
					state: 'refused',
					refusal: { name: 'ride_overlaps', field: 'started_at' }
				}),
				entry({ id: 'w1' })
			],
			status({ state: 'draining', waiting: 1, refused: 1 })
		);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await expect
			.element(
				sheet.getByText(
					'This couldn’t be saved to your account: ride_overlaps (started_at). It’s kept here until you discard it.'
				)
			)
			.toBeVisible();
		await expect.element(sheet.getByRole('button', { name: 'Try again' })).not.toBeInTheDocument();
		for (const name of ['Discard', 'Copy details']) {
			const button = sheet.getByRole('button', { name }).element();
			expect(button.getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
		}
		await settled(sheet.element());
		await expectNoAxeViolations('component');

		await sheet.getByRole('button', { name: 'Discard' }).click();
		const confirm = page.getByRole('alertdialog');
		await expect.element(confirm).toBeVisible();
		expect(store.discard).not.toHaveBeenCalled();
		await settled(confirm.element());
		await expect.element(confirm).toHaveAccessibleName('Discard Add a ride?');
		await expect
			.element(confirm)
			.toHaveAccessibleDescription('It is removed from this phone and will not be sent.');
		await expectNoAxeViolations('component');
		await confirm.getByRole('button', { name: 'Keep it' }).click();
		await expect.element(confirm).not.toBeInTheDocument();
		expect(store.discard).not.toHaveBeenCalled();
		expect(list).toHaveLength(2);

		await sheet.getByRole('button', { name: 'Discard' }).click();
		await page.getByRole('alertdialog').getByRole('button', { name: 'Discard' }).click();
		expect(store.discard).toHaveBeenCalledExactlyOnceWith({ ids: ['r1'] });
		await expect.element(sheet.getByText(/ride_overlaps/)).not.toBeInTheDocument();
		await expect.element(sheet.getByText('Add a ride')).toBeVisible();
	});

	it('says a refusal in the sentence the app gives for it, and copies the code all the same (KIT-47)', async () => {
		const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue();
		const refused = (id: string, name: string, field?: string) =>
			entry({ id, state: 'refused', refusal: { name, field } });
		const { store, outbox } = fakes(
			[refused('r1', 'ride_overlaps', 'started_at'), refused('r2', 'title_taken', 'title')],
			status({ state: 'draining', refused: 2 })
		);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			refusals: { ride_overlaps: 'Another ride was recorded at this time.' },
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		const rows = sheet.getByRole('listitem');
		await expect
			.element(
				rows
					.nth(0)
					.getByText(
						'This couldn’t be saved to your account: Another ride was recorded at this time. It’s kept here until you discard it.',
						{ exact: true }
					)
			)
			.toBeVisible();
		await expect.element(sheet.getByText(/ride_overlaps/)).not.toBeInTheDocument();
		// One without a sentence is said by its code, as before.
		await expect
			.element(rows.nth(1).getByText(/account: title_taken \(title\)\. It’s kept/))
			.toBeVisible();
		await rows.nth(0).getByRole('button', { name: 'Copy details' }).click();
		await expect.element(rows.nth(0).getByText('Copied')).toBeVisible();
		expect(writeText.mock.calls[0][0]).toMatch(/Refusal: ride_overlaps\nField: started_at$/);
	});

	it('shows a stuck entry with its sentence and Try again, Discard and Copy details', async () => {
		const { store, outbox } = fakes(
			[entry({ id: 's1', state: 'stuck', serverErrors: 5 })],
			status({ state: 'blocked', stuck: 1 })
		);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await expect
			.element(
				sheet.getByText(
					'Something went wrong on our side and this hasn’t been sent. Try again, or discard it.'
				)
			)
			.toBeVisible();
		for (const name of ['Try again', 'Discard', 'Copy details']) {
			await expect.element(sheet.getByRole('button', { name })).toBeVisible();
		}
		await settled(sheet.element());
		await expectNoAxeViolations('component');
		// One filled button in a sheet: Done (KIT-28).
		const filled = (name: string) =>
			getComputedStyle(sheet.getByRole('button', { name }).element()).backgroundColor;
		expect(filled('Try again')).toBe(filled('Discard'));
		expect(filled('Try again')).not.toBe(filled('Done'));
		await sheet.getByRole('button', { name: 'Try again' }).click();
		expect(outbox.retryStuck).toHaveBeenCalledExactlyOnceWith('s1');
	});

	it('acts on every entry of a group row at once', async () => {
		const { store, outbox } = fakes(
			[
				entry({ id: 'a', group: 'g', state: 'refused', refusal: { name: 'no' } }),
				entry({ id: 'b', group: 'g', state: 'refused', refusal: { name: 'no' } }),
				entry({ id: 'c', group: 'h', state: 'stuck' }),
				entry({ id: 'd', group: 'h', state: 'stuck' })
			],
			status({ refused: 2, stuck: 2, state: 'blocked' })
		);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await sheet.getByRole('button', { name: 'Try again' }).click();
		expect(outbox.retryStuck).toHaveBeenCalledTimes(2);
		expect(outbox.retryStuck).toHaveBeenCalledWith('c');
		expect(outbox.retryStuck).toHaveBeenCalledWith('d');
		await sheet.getByRole('button', { name: 'Discard' }).first().click();
		await page.getByRole('alertdialog').getByRole('button', { name: 'Discard' }).click();
		expect(store.discard).toHaveBeenCalledExactlyOnceWith({ ids: ['a', 'b'] });
	});

	it('Copy details copies a plain description of the entry and never its body', async () => {
		const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue();
		const { store, outbox } = fakes(
			[
				entry({
					id: 'r1',
					state: 'refused',
					createdAt: '2026-12-16T08:30:00.000Z',
					refusal: { name: 'ride_overlaps', field: 'started_at' }
				})
			],
			status({ refused: 1 })
		);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await sheet.getByRole('button', { name: 'Copy details' }).click();
		expect(writeText).toHaveBeenCalledOnce();
		const text = writeText.mock.calls[0][0];
		expect(text).toBe(
			[
				'Method: Add a ride',
				'Procedure: acme.v1.Rides/Add',
				'Created: 2026-12-16T08:30:00.000Z',
				'State: refused',
				'Refusal: ride_overlaps',
				'Field: started_at'
			].join('\n')
		);
		expect(text).not.toContain('request-body-value');
		await expect.element(sheet.getByText('Copied')).toBeVisible();
	});

	it('shows "Update ready" only when an update waits, and it calls onUpdate', async () => {
		const { store, outbox } = fakes([], idle);
		const onUpdate = vi.fn();
		const screen = await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: true,
			onUpdate
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await settled(sheet.element());
		await expectNoAxeViolations('component');
		await sheet.getByRole('button', { name: 'Update ready' }).click();
		expect(onUpdate).toHaveBeenCalledOnce();
		await screen.rerender({ updateReady: false });
		await expect
			.element(sheet.getByRole('button', { name: 'Update ready' }))
			.not.toBeInTheDocument();
	});

	it('"Update ready" is busy from the tap until onUpdate has settled, and is asked once', async () => {
		const { store, outbox } = fakes([], idle);
		let settle = () => {};
		const onUpdate = vi.fn(() => new Promise<void>((resolve) => (settle = resolve)));
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: true,
			onUpdate
		});
		const update = page
			.getByRole('dialog', { name: 'Sync' })
			.getByRole('button', { name: 'Update ready' });
		await update.click();
		await expect.element(update).toBeDisabled();
		await expect.element(update).toHaveAttribute('aria-busy', 'true');
		expect(onUpdate).toHaveBeenCalledOnce();
		settle();
		await expect.element(update).toBeEnabled();
		await expect.element(update).toHaveAttribute('aria-busy', 'false');
	});

	it('stays open while an update runs, and closing it afterwards calls the update off', async () => {
		const { store, outbox } = fakes([], idle);
		let settle = () => {};
		let signal: AbortSignal | undefined;
		const onUpdate = vi.fn((s: AbortSignal) => {
			signal = s;
			return new Promise<void>((resolve) => (settle = resolve));
		});
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: true,
			onUpdate
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		const done = sheet.getByRole('button', { name: 'Done' });
		await sheet.getByRole('button', { name: 'Update ready' }).click();
		await expect.element(done).toBeDisabled();
		await userEvent.keyboard('{Escape}');
		await sheet.getByRole('button', { name: 'Close' }).click();
		await new Promise((resolve) => setTimeout(resolve, 100));
		await expect.element(sheet).toBeVisible();
		expect(signal?.aborted).toBe(false);
		// What it returned has settled and the page is still here: a reload would now meet what the person does next.
		settle();
		await expect.element(done).toBeEnabled();
		expect(signal?.aborted).toBe(false);
		await done.click();
		await expect.element(sheet).not.toBeInTheDocument();
		expect(signal?.aborted).toBe(true);
	});

	it('a second "Update ready" calls the first off', async () => {
		const { store, outbox } = fakes([], idle);
		const signals: AbortSignal[] = [];
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: true,
			onUpdate: (s: AbortSignal) => void signals.push(s)
		});
		const update = page.getByRole('button', { name: 'Update ready' });
		await update.click();
		await expect.element(update).toBeEnabled();
		await update.click();
		expect(signals.map((s) => s.aborted)).toEqual([true, false]);
	});

	it('says why an update waits instead of offering it while something holds the page', async () => {
		const { store, outbox } = fakes([], idle);
		const props = { open: true, outbox, store, names, onUpdate: vi.fn() };
		const updateHeld = 'An update is ready. Finish your ride first.';
		const screen = await renderInMain(SyncSheet, { ...props, updateReady: true, updateHeld });
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		const update = sheet.getByRole('button', { name: 'Update ready' });
		await expect.element(sheet.getByText(updateHeld)).toBeVisible();
		await expect.element(update).not.toBeInTheDocument();
		await settled(sheet.element());
		await expectNoAxeViolations('component');
		await screen.rerender({ updateHeld: undefined });
		await expect.element(update).toBeVisible();
		// Nothing waits: a hold alone says nothing.
		await screen.rerender({ updateReady: false, updateHeld });
		await expect.element(update).not.toBeInTheDocument();
		await expect.element(sheet.getByText(updateHeld)).not.toBeInTheDocument();
	});

	it('says what the status handed it before everything else (KIT-55)', async () => {
		const { store, outbox } = fakes([entry({ id: 'a' })], status({ waiting: 1, persisted: false }));
		const note = 'Sign in when you finish this ride.';
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			note,
			updateReady: true,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		const line = sheet.getByText(note);
		await expect.element(line).toBeVisible();
		for (const later of [
			sheet.getByText('The browser may remove unsent changes'),
			sheet.getByRole('button', { name: 'Update ready' })
		])
			expect(
				line.element().compareDocumentPosition(later.element()) & Node.DOCUMENT_POSITION_FOLLOWING
			).toBeTruthy();
	});

	it('warns that the browser may remove unsent changes only when storage is not persisted', async () => {
		const { store, outbox, emit } = fakes(
			[entry({ id: 'a' })],
			status({ waiting: 1, persisted: false })
		);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await expect.element(sheet.getByText('The browser may remove unsent changes')).toBeVisible();
		const help = sheet.getByText('Open the app with a connection to send them.');
		await expect.element(help).toBeVisible();
		await settled(sheet.element());
		await expectNoAxeViolations('component');
		// A connection sends nothing that was refused.
		emit({ waiting: 0, refused: 1 });
		await expect.element(help).not.toBeInTheDocument();
		await expect.element(sheet.getByText('The browser may remove unsent changes')).toBeVisible();
	});

	it('follows the status: an entry that arrives appears, an empty list says so', async () => {
		const { store, outbox, emit, list } = fakes([], idle);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await expect.element(sheet.getByText('Nothing is waiting to be sent.')).toBeVisible();
		list.push(entry({ id: 'new' }));
		emit({ state: 'draining', waiting: 1 });
		await expect.element(sheet.getByText('Add a ride')).toBeVisible();
		await expect.element(sheet.getByText('Nothing is waiting to be sent.')).not.toBeInTheDocument();
	});

	it('says what only the app holds, with the way to it, and not that nothing waits', async () => {
		const { store, outbox } = fakes([], status({}));
		const screen = await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			unsent: unsent(1),
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await expect.element(sheet.getByText('A ride on this phone was not uploaded.')).toBeVisible();
		const link = sheet.getByRole('link', { name: 'Your rides' });
		expect(link.element().getAttribute('href')).toBe('/rides');
		await expect.element(sheet.getByText('Nothing is waiting to be sent.')).not.toBeInTheDocument();
		await settled(sheet.element());
		await expectNoAxeViolations('component');
		await screen.rerender({ unsent: undefined });
		await expect.element(sheet.getByText('Nothing is waiting to be sent.')).toBeVisible();
	});

	it('Done closes the sheet', async () => {
		const { store, outbox } = fakes([], idle);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		const done = sheet.getByRole('button', { name: 'Done' });
		await settled(sheet.element());
		expect(done.element().getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
		await done.click();
		await expect.element(sheet).not.toBeInTheDocument();
	});
	it('a group Discard states its parts and removes exactly the entries it showed', async () => {
		const { store, outbox, list, emit } = fakes(
			[
				entry({ id: 'a', group: 'g', state: 'refused', refusal: { name: 'no' } }),
				entry({ id: 'b', group: 'g', state: 'refused', refusal: { name: 'no' } })
			],
			status({ refused: 2 })
		);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await sheet.getByRole('button', { name: 'Discard' }).click();
		const confirm = page.getByRole('alertdialog', { name: 'Discard Add a ride?' });
		await expect
			.element(confirm)
			.toHaveAccessibleDescription(
				'2 parts of it are removed from this phone and will not be sent.'
			);
		// A third entry joins the group after the list was read, before the click.
		list.push(entry({ id: 'late', group: 'g', state: 'refused', refusal: { name: 'no' } }));
		await confirm.getByRole('button', { name: 'Discard' }).click();
		expect(store.discard).toHaveBeenCalledExactlyOnceWith({ ids: ['a', 'b'] });
		expect(list.map((e) => e.id)).toEqual(['late']);
		emit();
		await expect.element(sheet.getByText('Add a ride')).toBeVisible();
	});

	it('keeps the dialog title while it closes and moves focus into the sheet after a discard', async () => {
		const { store, outbox } = fakes([
			entry({ id: 'r1', state: 'refused', refusal: { name: 'no' } })
		]);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await sheet.getByRole('button', { name: 'Discard' }).click();
		const confirm = page.getByRole('alertdialog');
		await confirm.getByRole('button', { name: 'Discard' }).click();
		await expect.element(confirm).not.toBeInTheDocument();
		await expect.element(sheet.getByText('Sync', { exact: true })).toHaveFocus();
		expect(document.body.textContent).not.toContain('Discard ?');
	});

	it('opens with the focus on its title, in view on a small window too', async () => {
		await page.viewport(320, 400);
		document.documentElement.style.fontSize = '200%';
		onTestFinished(async () => {
			document.documentElement.style.fontSize = '';
			await page.viewport(414, 896);
		});
		const many = Array.from({ length: 6 }, (_, i) => entry({ id: `w${i}` }));
		const { store, outbox } = fakes(many, status({ waiting: 6, persisted: false }));
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await expect
			.element(sheet.getByText('Open the app with a connection to send them.'))
			.toBeInTheDocument();
		await new Promise((r) => setTimeout(r, 300));
		const title = sheet.getByText('Sync', { exact: true });
		await expect.element(title).toHaveFocus();
		const { top, bottom } = title.element().getBoundingClientRect();
		expect(top).toBeGreaterThanOrEqual(0);
		expect(bottom).toBeLessThanOrEqual(400);
	});

	it('splits a group by state and by refusal, so a row never mixes them', async () => {
		const { store, outbox } = fakes(
			[
				entry({ id: 'a', group: 'g', state: 'refused', refusal: { name: 'overlaps' } }),
				entry({ id: 'b', group: 'g', state: 'refused', refusal: { name: 'too_long' } }),
				entry({ id: 'c', group: 'g', state: 'refused', refusal: { name: 'overlaps' } }),
				entry({ id: 'd', group: 'g' })
			],
			status({ waiting: 1, refused: 3 })
		);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		expect(sheet.getByRole('listitem').elements()).toHaveLength(3);
		await expect.element(sheet.getByText(/overlaps/)).toBeVisible();
		await expect.element(sheet.getByText(/too_long/)).toBeVisible();
		await settled(sheet.element());
		await expectNoAxeViolations('component');
	});

	it('shows no empty sentence while loading, and a spinner instead', async () => {
		const { store, outbox } = fakes([], idle);
		let release!: (e: Entry[]) => void;
		store.entries = vi.fn(() => new Promise<Entry[]>((r) => (release = r)));
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await expect.element(sheet.getByText('Loading')).toBeInTheDocument();
		await expect.element(sheet.getByText('Nothing is waiting to be sent.')).not.toBeInTheDocument();
		release([]);
		await expect.element(sheet.getByText('Nothing is waiting to be sent.')).toBeVisible();
	});

	it('says so when the entries cannot be read, and Try again reads them again', async () => {
		const { store, outbox } = fakes([entry({ id: 'a' })], status({ waiting: 1 }));
		const read = store.entries;
		store.entries = vi.fn().mockRejectedValueOnce(new Error('closed')).mockImplementation(read);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await expect
			.element(sheet.getByRole('alert'))
			.toHaveTextContent('Couldn’t read what is saved on this phone.');
		await expect.element(sheet.getByText('Nothing is waiting to be sent.')).not.toBeInTheDocument();
		await settled(sheet.element());
		await expectNoAxeViolations('component');
		await sheet.getByRole('button', { name: 'Try again' }).click();
		await expect.element(sheet.getByText('Add a ride')).toBeVisible();
		await expect.element(sheet.getByRole('alert')).not.toBeInTheDocument();
	});

	it('shows a status line when Discard fails, and keeps the entry', async () => {
		const { store, outbox } = fakes([
			entry({ id: 'r1', state: 'refused', refusal: { name: 'no' } })
		]);
		store.discard = vi.fn().mockRejectedValue(new Error('closed'));
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await sheet.getByRole('button', { name: 'Discard' }).click();
		await page.getByRole('alertdialog').getByRole('button', { name: 'Discard' }).click();
		await expect.element(sheet.getByText('Couldn’t discard')).toBeVisible();
		await expect.element(sheet.getByText('Add a ride')).toBeVisible();
	});

	it('Try again tries every entry of a group and reports a failure', async () => {
		const { store, outbox } = fakes([
			entry({ id: 'c', group: 'h', state: 'stuck' }),
			entry({ id: 'd', group: 'h', state: 'stuck' })
		]);
		outbox.retryStuck = vi.fn(async (id: string) => {
			if (id === 'c') throw new Error('closed');
		});
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		await sheet.getByRole('button', { name: 'Try again' }).click();
		expect(outbox.retryStuck).toHaveBeenCalledTimes(2);
		expect(outbox.retryStuck).toHaveBeenCalledWith('d');
		await expect.element(sheet.getByText('Couldn’t try again')).toBeVisible();
	});

	it('says "Couldn\'t copy" when the clipboard is missing or refuses', async () => {
		const { store, outbox } = fakes([
			entry({ id: 'r1', state: 'refused', refusal: { name: 'no' } })
		]);
		await renderInMain(SyncSheet, {
			open: true,
			outbox,
			store,
			names,
			updateReady: false,
			onUpdate: noop
		});
		const sheet = page.getByRole('dialog', { name: 'Sync' });
		vi.spyOn(navigator, 'clipboard', 'get').mockReturnValue(undefined as unknown as Clipboard);
		await sheet.getByRole('button', { name: 'Copy details' }).click();
		await expect.element(sheet.getByText('Couldn’t copy')).toBeVisible();
	});
});
