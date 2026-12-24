import { afterEach, describe, expect, it, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { kit } from './app/kit.svelte.js';
import AlertDialogHarness from './fixtures/AlertDialogHarness.svelte';
import ConfirmFormHarness from './fixtures/ConfirmFormHarness.svelte';
import DialogHarness from './fixtures/DialogHarness.svelte';
import DialogInFormHarness from './fixtures/DialogInFormHarness.svelte';
import DrawerHarness from './fixtures/DrawerHarness.svelte';
import QuestionOverSheetHarness from './fixtures/QuestionOverSheetHarness.svelte';
import SheetHarness from './fixtures/SheetHarness.svelte';
import { closeAnyDrawer, renderInMain, settled } from './render.js';

const style = (el: Element) => getComputedStyle(el);
const box = (el: Element) => el.getBoundingClientRect();
const middle = (el: Element) => (box(el).top + box(el).bottom) / 2;
const inside = (panel: Element, slot: string) => panel.querySelector(`[data-slot$="-${slot}"]`)!;

afterEach(async () => {
	await closeAnyDrawer();
	vi.unstubAllGlobals();
	kit.reset();
	document.documentElement.style.fontSize = '';
	await page.viewport(414, 896);
});

/** Renders one of the three, opens it and waits until it stands still. */
async function open(kind: 'dialog' | 'alert dialog' | 'sheet', props: { title?: string } = {}) {
	const screen =
		kind === 'dialog'
			? await renderInMain(DialogHarness, props)
			: kind === 'alert dialog'
				? await renderInMain(AlertDialogHarness, props)
				: await renderInMain(SheetHarness, props);
	await screen.getByRole('button').click();
	const panel = page.getByRole(kind === 'alert dialog' ? 'alertdialog' : 'dialog');
	await expect.element(panel).toBeVisible();
	await settled(panel.element());
	return panel;
}

describe('a long name in a dialog or a sheet (KIT-42)', () => {
	const title = 'Unlink alexandra.montgomery.of.the.night.shift and alexandra.montgomery?';

	for (const kind of ['dialog', 'alert dialog', 'sheet'] as const) {
		it(`${kind}: wraps inside the box at 390 px and 200 % text, clear of Close and of what follows`, async () => {
			await page.viewport(390, 844);
			document.documentElement.style.fontSize = '200%';
			const panel = (await open(kind, { title })).element();
			expect(panel.scrollWidth).toBe(panel.clientWidth);
			expect(box(panel).right).toBeLessThanOrEqual(390);
			const text = document.createRange();
			text.selectNodeContents(inside(panel, 'title'));
			const close = panel.querySelector('[data-slot$="-close"].absolute');
			for (const line of text.getClientRects()) {
				expect(line.right).toBeLessThanOrEqual(box(panel).right);
				if (close) expect(line.right).toBeLessThanOrEqual(box(close).left);
			}
			const header = inside(panel, 'header');
			expect(text.getBoundingClientRect().bottom).toBeLessThanOrEqual(box(header).bottom);
			expect(header.scrollHeight).toBeLessThanOrEqual(header.clientHeight);
		});
	}

	it('a dialog taller than the window scrolls inside its box', async () => {
		await page.viewport(390, 300);
		document.documentElement.style.fontSize = '200%';
		for (const kind of ['dialog', 'alert dialog'] as const) {
			const panel = (await open(kind, { title })).element();
			expect(box(panel).top, kind).toBeGreaterThanOrEqual(0);
			expect(box(panel).bottom, kind).toBeLessThanOrEqual(300);
			expect(panel.scrollHeight, kind).toBeGreaterThan(panel.clientHeight);
			await userEvent.keyboard('{Escape}');
			document.querySelector('main')!.remove();
		}
	});
});

describe('the title and Close are on one line (KIT-13)', () => {
	for (const side of ['bottom', 'right'] as const) {
		it(`${side} sheet: level with a title alone, and in the middle of a title with a second line`, async () => {
			const screen = await renderInMain(SheetHarness, { side, description: '' });
			await screen.getByRole('button').click();
			const sheet = page.getByRole('dialog', { name: 'New note' });
			await expect.element(sheet).toBeVisible();
			await settled(sheet.element());
			const panel = sheet.element();
			const close = sheet.getByRole('button', { name: 'Close' }).element();
			expect(middle(close)).toBeCloseTo(middle(inside(panel, 'title')), 0);
			await screen.rerender({ side, description: 'Write it, then save.' });
			expect(middle(close)).toBeCloseTo(middle(inside(panel, 'header')), 0);
			expect(box(inside(panel, 'title')).bottom).toBeLessThan(middle(close) + 4);
		});
	}

	it('dialog: Close is level with the first line of the title', async () => {
		const dialog = await open('dialog');
		const close = dialog.getByRole('button', { name: 'Close' }).element();
		expect(Math.abs(middle(close) - middle(inside(dialog.element(), 'title')))).toBeLessThan(2);
	});
});

describe('the action comes first, then Cancel (KIT-45)', () => {
	for (const [kind, action, cancel] of [
		['dialog', 'Save', 'Cancel'],
		['alert dialog', 'Revoke token', 'Keep it'],
		['sheet', 'Save', 'Cancel']
	] as const) {
		it(`${kind}: on one row, and first when they stack`, async () => {
			for (const [width, text] of [
				[1280, ''],
				[390, '200%']
			] as const) {
				await page.viewport(width, 844);
				document.documentElement.style.fontSize = text;
				const panel = await open(kind);
				const first = panel.getByRole('button', { name: action }).element();
				const second = panel.getByRole('button', { name: cancel }).element();
				if (text) expect(box(first).bottom).toBeLessThanOrEqual(box(second).top);
				else {
					expect(box(first).top).toBe(box(second).top);
					expect(box(first).right).toBeLessThanOrEqual(box(second).left);
				}
				await userEvent.keyboard('{Escape}');
				document.querySelector('main')!.remove();
			}
		});
	}

	it('Cancel closes a question that stands in a form, and sends nothing', async () => {
		const onsubmit = vi.fn();
		const screen = await renderInMain(ConfirmFormHarness, { onsubmit });
		await screen.getByRole('button').click();
		const dialog = page.getByRole('alertdialog');
		// As voice control and extensions press a button: the form is still there when the browser acts on the click.
		(dialog.getByRole('button', { name: 'Cancel' }).element() as HTMLElement).click();
		await expect.element(dialog).not.toBeInTheDocument();
		expect(onsubmit).not.toHaveBeenCalled();
	});

	for (const kind of ['dialog', 'sheet', 'alert dialog'] as const) {
		it(`${kind}: neither what opens it nor what closes it sends the form it stands in`, async () => {
			const onsubmit = vi.fn();
			const screen = await renderInMain(DialogInFormHarness, { kind, onsubmit });
			await screen.getByRole('button', { name: 'Open' }).click();
			const panel = page.getByRole(kind === 'alert dialog' ? 'alertdialog' : 'dialog');
			await expect.element(panel).toBeVisible();
			expect(onsubmit).not.toHaveBeenCalled();
			(panel.getByRole('button', { name: 'Leave' }).element() as HTMLElement).click();
			await expect.element(panel).not.toBeInTheDocument();
			expect(onsubmit).not.toHaveBeenCalled();
		});
	}

	it("a dialog's Close drawn by the app keeps the type the app gives it", async () => {
		const onsubmit = vi.fn();
		const screen = await renderInMain(DialogInFormHarness, { kind: 'dialog', onsubmit });
		await screen.getByRole('button', { name: 'Open' }).click();
		(page.getByRole('button', { name: 'Send' }).element() as HTMLElement).click();
		expect(onsubmit).toHaveBeenCalledExactlyOnceWith('inside');
		await expect.element(page.getByRole('dialog')).not.toBeInTheDocument();
	});

	it('an alert dialog opens with the focus on its Cancel', async () => {
		const dialog = await open('alert dialog');
		await expect.element(dialog.getByRole('button', { name: 'Keep it' })).toHaveFocus();
	});

	for (const [width, height] of [
		[320, 480],
		[740, 300]
	]) {
		it(`an alert dialog whose Cancel is below its window opens on its title, at the top: ${width} × ${height}, 200 % text`, async () => {
			await page.viewport(width, height);
			document.documentElement.style.fontSize = '200%';
			const dialog = await open('alert dialog');
			const panel = dialog.element();
			const cancel = dialog.getByRole('button', { name: 'Keep it' });
			expect(box(cancel.element()).bottom).toBeGreaterThan(box(panel).bottom);
			await expect.element(dialog.getByRole('heading')).toHaveFocus();
			expect(panel.scrollTop).toBe(0);
			await userEvent.keyboard('{Tab}{Tab}');
			await expect.element(cancel).toHaveFocus();
			expect(box(cancel.element()).bottom).toBeLessThanOrEqual(box(panel).bottom);
		});
	}

	// A tap as touch and mouse give it: a click with a place, at whatever lies there.
	const tap = (x: number, y: number, target = document.elementFromPoint(x, y)!) =>
		target.dispatchEvent(
			new MouseEvent('click', {
				bubbles: true,
				cancelable: true,
				detail: 1,
				clientX: x,
				clientY: y
			})
		);

	for (const [name, answer] of [
		['the action', 'Revoke token'],
		['Cancel', 'Keep it']
	]) {
		it(`a double tap on what opens an alert dialog does not answer it, where ${name} comes to lie`, async () => {
			const onconfirm = vi.fn();
			const screen = await renderInMain(AlertDialogHarness, { onconfirm });
			const trigger = screen.getByRole('button').element() as HTMLElement;
			trigger.click();
			const dialog = page.getByRole('alertdialog');
			const button = dialog.getByRole('button', { name: answer });
			await expect.element(button).toBeVisible();
			const { left, top } = box(button.element());
			await userEvent.keyboard('{Escape}');
			await expect.element(dialog).not.toBeInTheDocument();

			tap(left + 20, top + 20, trigger);
			await expect.element(button).toBeVisible();
			tap(left + 24, top + 22);
			tap(left + 20, top + 20);
			await new Promise((resolve) => setTimeout(resolve, 100));
			await expect.element(dialog).toBeVisible();
			expect(onconfirm).not.toHaveBeenCalled();

			await new Promise((resolve) => setTimeout(resolve, 600));
			tap(left + 20, top + 20);
			if (answer === 'Keep it') await expect.element(dialog).not.toBeInTheDocument();
			else expect(onconfirm).toHaveBeenCalledTimes(1);
		});
	}

	for (const from of ['a sheet', 'a toast'] as const) {
		it(`a double tap on a button of ${from} does not answer the question that it opens, nor closes what lies under it`, async () => {
			const onanswer = vi.fn();
			await renderInMain(QuestionOverSheetHarness, { onanswer, inToast: from === 'a toast' });
			const sheet = page.getByRole('dialog', { name: 'More' });
			if (from === 'a sheet') {
				await page.getByRole('button', { name: 'More' }).click();
				await expect.element(sheet).toBeVisible();
				await settled(sheet.element());
			}
			const leave = page.getByRole('button', { name: 'Leave' });
			await expect.element(leave).toBeVisible();
			const opener = leave.element() as HTMLElement;
			opener.click();
			const question = page.getByRole('alertdialog');
			const yes = question.getByRole('button', { name: 'Sign out' });
			await expect.element(yes).toBeVisible();
			const { left, top } = box(yes.element());
			await question.getByRole('button', { name: 'Stay' }).click();
			await expect.element(question).not.toBeInTheDocument();

			// The button lies where the answer comes to lie.
			tap(left + 20, top + 20, opener);
			await expect.element(yes).toBeVisible();
			tap(left + 22, top + 21);
			// Beside the question, over the sheet or the page.
			tap(4, 200);
			await new Promise((resolve) => setTimeout(resolve, 600));
			await expect.element(question).toBeVisible();
			expect(onanswer).not.toHaveBeenCalled();
			if (from === 'a sheet')
				expect(document.querySelector('[data-slot="sheet-content"]')).not.toBeNull();
			tap(left + 20, top + 20);
			expect(onanswer).toHaveBeenCalledTimes(1);
		});
	}

	it("a double tap on a button of a page in the shell's sheet neither answers its question nor closes the sheet", async () => {
		vi.stubGlobal('fetch', async () => new Response(null, { status: 401 }));
		await renderInMain(DrawerHarness, { href: '/entries/leave' });
		const link = page.getByRole('link', { name: 'Add user' }).element() as HTMLElement;
		// The second tap comes while the sheet loads.
		for (let i = 0; i < 2; i++) tap(box(link).left + 5, middle(link), link);
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await expect.element(sheet).toBeVisible();
		await settled(sheet.element());
		expect(kit.preloads).toEqual(['/entries/leave']);

		const opener = sheet.getByRole('button', { name: 'Revoke' }).element() as HTMLElement;
		opener.click();
		const question = page.getByRole('alertdialog');
		const yes = question.getByRole('button', { name: 'Revoke token' });
		await expect.element(yes).toBeVisible();
		const { left, top } = box(yes.element());
		await question.getByRole('button', { name: 'Keep it' }).click();
		await expect.element(question).not.toBeInTheDocument();

		tap(left + 20, top + 20, opener);
		await expect.element(yes).toBeVisible();
		tap(left + 22, top + 21);
		tap(4, 100);
		await new Promise((resolve) => setTimeout(resolve, 600));
		await expect.element(question).toBeVisible();
		tap(left + 20, top + 20);
		await expect.element(page.getByText('Answered')).toBeVisible();
		await question.getByRole('button', { name: 'Keep it' }).click();
		await expect.element(question).not.toBeInTheDocument();
		await expect.element(sheet).toBeVisible();
	});

	it('an alert dialog takes a tap at another place, and a key, at once', async () => {
		const onconfirm = vi.fn();
		const screen = await renderInMain(AlertDialogHarness, { onconfirm });
		const trigger = screen.getByRole('button').element() as HTMLElement;
		const action = page.getByRole('button', { name: 'Revoke token' });
		tap(0, 0, trigger);
		await expect.element(action).toBeVisible();
		const { left, top } = box(action.element());
		tap(left + 20, top + 20);
		expect(onconfirm).toHaveBeenCalledTimes(1);
		await userEvent.keyboard('{Escape}');
		await expect.element(action).not.toBeInTheDocument();

		tap(left + 20, top + 20, trigger);
		await expect.element(page.getByRole('button', { name: 'Keep it' })).toHaveFocus();
		await userEvent.keyboard('{Enter}');
		await expect.element(action).not.toBeInTheDocument();
	});
});

it('Dialog and AlertDialog are one box (KIT-30)', async () => {
	await page.viewport(1280, 844);
	const look = async (kind: 'dialog' | 'alert dialog') => {
		const panel = (await open(kind)).element();
		const s = style(panel);
		const words = (slot: string) => style(inside(panel, slot)).fontSize;
		const found = {
			padding: s.padding,
			radius: s.borderRadius,
			text: s.fontSize,
			width: box(panel).width,
			gap: s.rowGap,
			shadow: s.boxShadow,
			background: s.backgroundColor,
			title: words('title'),
			description: words('description')
		};
		await userEvent.keyboard('{Escape}');
		document.querySelector('main')!.remove();
		return found;
	};
	const dialog = await look('dialog');
	expect(dialog).toEqual(await look('alert dialog'));
	expect(dialog).toMatchObject({ padding: '16px', radius: '16px', text: '15px' });
});

describe('a question stands on what asked it (KIT-51)', () => {
	it('an alert dialog opened from a sheet lies above it, and Stay leads back to its button', async () => {
		await renderInMain(QuestionOverSheetHarness, {});
		await page.getByRole('button', { name: 'More' }).click();
		const leave = page.getByRole('button', { name: 'Leave' });
		await expect.element(leave).toBeVisible();
		await settled(page.getByRole('dialog').element());
		await leave.click();
		const question = page.getByRole('alertdialog');
		await expect.element(question).toBeVisible();
		const { left, top, right, bottom } = box(question.element());
		const at = (x: number, y: number) => document.elementFromPoint(x, y);
		for (const el of [at(left + 9, top + 9), at(right - 9, bottom - 9)])
			expect(question.element().contains(el)).toBe(true);
		// The sheet behind it takes no tap.
		expect(document.querySelector('[data-slot="sheet-content"]')!.contains(at(4, 890))).toBe(false);
		await question.getByRole('button', { name: 'Stay' }).click();
		await expect.element(question).not.toBeInTheDocument();
		await expect.element(leave).toHaveFocus();
	});
});
