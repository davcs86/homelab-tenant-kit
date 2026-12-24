import { describe, expect, it } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { expectNoAxeViolations } from './axe.js';
import AlertDialogHarness from './fixtures/AlertDialogHarness.svelte';
import FieldsetHarness from './fixtures/FieldsetHarness.svelte';
import FormActionsHarness from './fixtures/FormActionsHarness.svelte';
import NativeSelectHarness from './fixtures/NativeSelectHarness.svelte';
import RadioGroupHarness from './fixtures/RadioGroupHarness.svelte';
import SummaryHarness from './fixtures/SummaryHarness.svelte';
import { renderInMain, settled } from './render.js';

const token = (name: string) =>
	getComputedStyle(document.documentElement).getPropertyValue(name).trim();
const style = (el: Element) => getComputedStyle(el);

/** Runs `check` at a window width, with the root text at `text` ('' is 100 %). */
async function at(width: number, text: string, check: () => void | Promise<void>): Promise<void> {
	const root = document.documentElement;
	try {
		await page.viewport(width, 844);
		root.style.fontSize = text;
		await check();
	} finally {
		root.style.fontSize = '';
		await page.viewport(414, 896);
	}
}

describe('FormActions (KIT-07)', () => {
	it('two short labels stand side by side at equal width from 326 px of screen, and stack at 200 % text', async () => {
		const screen = await renderInMain(FormActionsHarness, {});
		const row = document.querySelector<HTMLElement>('[data-slot="form-actions"]')!;
		const box = (name: string) => screen.getByText(name).element().getBoundingClientRect();
		await at(326, '', () => {
			expect(box('Cancel').top).toBe(box('Save').top);
			expect(box('Cancel').width).toBe(box('Save').width);
			expect(box('Save').width).toBeGreaterThanOrEqual(150);
			expect(box('Save').height).toBe(56);
		});
		await at(390, '200%', () => {
			expect(box('Cancel').top).toBeGreaterThan(box('Save').bottom);
			expect(row.scrollWidth).toBe(row.clientWidth);
		});
	});

	it('a long label takes a line of its own, and wraps inside its button where the row is narrower', async () => {
		const screen = await renderInMain(FormActionsHarness, { submit: 'Change single sign-on' });
		const row = document.querySelector<HTMLElement>('[data-slot="form-actions"]')!;
		const long = screen.getByRole('button', { name: 'Change single sign-on' }).element();
		const cancel = screen.getByRole('link', { name: 'Cancel' }).element();
		const fits = () => {
			expect(long.scrollWidth).toBeLessThanOrEqual(long.clientWidth);
			expect(long.getBoundingClientRect().right).toBeLessThanOrEqual(
				row.getBoundingClientRect().right + 0.5
			);
		};
		await at(360, '', () => {
			fits();
			expect(cancel.getBoundingClientRect().top).toBeGreaterThan(
				long.getBoundingClientRect().bottom
			);
		});
		await at(320, '200%', () => {
			fits();
			expect(row.scrollWidth).toBe(row.clientWidth);
			const label = document.createRange();
			label.selectNodeContents(long);
			expect(label.getClientRects().length).toBe(2);
			expect(style(cancel).textAlign).toBe('center');
		});
	});

	it('AlertDialog.Footer is the same row: a long answer stays inside the dialog', async () => {
		const screen = await renderInMain(AlertDialogHarness, {
			confirm: 'Sign out and keep 2 changes on this device'
		});
		await at(1280, '', async () => {
			await screen.getByRole('button', { name: 'Revoke' }).click();
			const dialog = page.getByRole('alertdialog', { name: 'Revoke this token?' });
			await expect.element(dialog).toBeVisible();
			await settled(dialog.element());
			const panel = dialog.element().getBoundingClientRect();
			for (const name of ['Keep it', 'Sign out and keep 2 changes on this device']) {
				const button = dialog.getByRole('button', { name }).element().getBoundingClientRect();
				expect(button.right, name).toBeLessThanOrEqual(panel.right - 16);
				expect(button.left, name).toBeGreaterThanOrEqual(panel.left + 16);
			}
			await userEvent.keyboard('{Escape}');
		});
		// On a phone the answer takes two lines, clear of the button's edge above and below too.
		await at(360, '', async () => {
			await screen.getByRole('button', { name: 'Revoke' }).click();
			const answer = page.getByRole('button', { name: /^Sign out and keep/ });
			await expect.element(answer).toBeVisible();
			await settled(answer.element());
			const label = document.createRange();
			label.selectNodeContents(answer.element());
			const [text, button] = [label, answer.element()].map((x) => x.getBoundingClientRect());
			expect(text.height).toBeGreaterThan(40);
			expect(text.top - button.top).toBeGreaterThanOrEqual(6);
			expect(button.bottom - text.bottom).toBeGreaterThanOrEqual(6);
			await userEvent.keyboard('{Escape}');
		});
	});
});

describe('Fieldset (KIT-35, KIT-20)', () => {
	it('names the group by its legend in the label style, and ties hint and message to it', async () => {
		const screen = await renderInMain(FieldsetHarness, { hint: 'What the token may do' });
		const group = screen.getByRole('group', { name: 'Scopes' });
		expect(group.element().tagName).toBe('FIELDSET');
		await expect.element(group).toHaveAccessibleDescription('What the token may do');
		const legend = screen.getByText('Scopes', { exact: true }).element();
		expect(legend.tagName).toBe('LEGEND');
		expect(style(legend).fontSize).toBe('13.5px');
		expect(style(legend).fontWeight).toBe('600');
		expect(style(legend).color).toBe(token('--foreground'));
		await expectNoAxeViolations('component');

		await screen.rerender({ error: 'Choose at least one scope' });
		await expect
			.element(group)
			.toHaveAccessibleDescription('What the token may do Choose at least one scope');
		const message = screen.getByText('Choose at least one scope').element();
		expect(style(message).color).toBe(token('--destructive'));
		expect(style(message).fontSize).toBe('12.5px');
		expect(style(message).fontWeight).toBe('600');
		const last = screen.getByRole('checkbox', { name: 'items.write' }).element();
		expect(message.getBoundingClientRect().top).toBeGreaterThan(
			last.getBoundingClientRect().bottom
		);
		await expectNoAxeViolations('component');
	});

	it('keeps the description its caller gives, and disables the whole group', async () => {
		const screen = await renderInMain(FieldsetHarness, {
			describedby: 'note',
			error: 'Choose at least one scope',
			disabled: true
		});
		await expect
			.element(screen.getByRole('group', { name: 'Scopes' }))
			.toHaveAccessibleDescription('A note beside the group. Choose at least one scope');
		await expect.element(screen.getByRole('checkbox', { name: 'items.read' })).toBeDisabled();
	});

	it('RadioGroup draws the same legend, and takes the hint and the message of a Fieldset', async () => {
		const screen = await renderInMain(RadioGroupHarness, {
			hint: 'You can change it later',
			error: 'Choose a theme'
		});
		const legend = screen.getByText('Theme', { exact: true }).element();
		expect(style(legend).fontWeight).toBe('600');
		expect(style(legend).color).toBe(token('--foreground'));
		await expect
			.element(screen.getByRole('group', { name: 'Theme' }))
			.toHaveAccessibleDescription('You can change it later Choose a theme');
		const hint = screen.getByText('You can change it later').element();
		const last = screen.getByRole('radio', { name: 'Auto' }).element().closest('label')!;
		expect(hint.getBoundingClientRect().top - last.getBoundingClientRect().bottom).toBe(8);
	});
});

describe('NativeSelect (KIT-35)', () => {
	it("is a native select in the Input's box, with a 16 px chevron 12 px from its end", async () => {
		const screen = await renderInMain(NativeSelectHarness, {});
		const select = screen.getByLabelText('Expires after');
		const el = select.element() as HTMLSelectElement;
		expect(el.tagName).toBe('SELECT');
		expect(style(el).height).toBe('48px');
		expect(style(el).fontSize).toBe('16px');
		expect(style(el).borderTopLeftRadius).toBe('8px');
		expect(style(el).appearance).toBe('none');
		expect(style(el).paddingLeft).toBe('12px');
		expect(style(el).paddingRight).toBe('36px');
		const chevron = el.parentElement!.querySelector('svg')!;
		expect(chevron.getAttribute('aria-hidden')).toBe('true');
		expect(style(chevron).width).toBe('16px');
		expect(style(chevron).pointerEvents).toBe('none');
		expect(el.getBoundingClientRect().right - chevron.getBoundingClientRect().right).toBe(12);
		await expect.element(select).toHaveAccessibleDescription('Then it stops working');
		await expectNoAxeViolations('component');
	});

	it('binds its value, keeps an option marked selected, and posts as a plain field', async () => {
		const screen = await renderInMain(NativeSelectHarness, {});
		const form = screen.getByRole('form', { name: 'Token' }).element() as HTMLFormElement;
		expect([...new FormData(form)]).toEqual([
			['days', '30'],
			['unit', 'lb']
		]);
		await screen.getByLabelText('Expires after').selectOptions('7 days');
		await expect.element(screen.getByText('7', { exact: true })).toBeVisible();
		expect(new FormData(form).get('days')).toBe('7');
	});

	it('has the refused and the focused state of Input, and dims whole when disabled', async () => {
		const screen = await renderInMain(NativeSelectHarness, { error: 'Choose a lifetime' });
		const select = screen.getByLabelText('Expires after').element() as HTMLSelectElement;
		expect(select.getAttribute('aria-invalid')).toBe('true');
		expect(style(select).borderColor).toBe(token('--destructive'));
		await screen.rerender({ error: undefined });
		select.focus({ focusVisible: true } as FocusOptions);
		expect(style(select).borderColor).toBe(token('--primary'));
		expect(style(select).outlineStyle).toBe('none');
		expect(style(select).boxShadow).toContain('0px 0px 0px 3px');
		await screen.rerender({ disabled: true });
		expect(style(select).opacity).toBe('0.5');
		expect(style(select.parentElement!.querySelector('svg')!).opacity).toBe('0.5');
	});
});

describe('FormErrorSummary (KIT-09, KIT-10, KIT-50)', () => {
	const errors = [
		{ field: 'email', message: 'Enter an email address' },
		{ field: 'phone', message: 'Enter a phone number' }
	];

	it('says "Check the fields with a message." in the look of an error Alert', async () => {
		const screen = await renderInMain(SummaryHarness, { errors });
		const summary = screen.getByRole('alert', { name: 'Check the fields with a message.' });
		await expect.element(summary).toBeVisible();
		expect(style(summary.element()).borderColor).toBe(token('--foreground'));
		expect(style(summary.element()).backgroundColor).toBe(token('--background'));
		for (const el of summary.element().querySelectorAll('h2, a, span')) {
			expect(style(el).color, el.textContent!).toBe(token('--foreground'));
		}
		await expectNoAxeViolations('component');
	});

	it('each error is a block link of at least 44 px', async () => {
		const screen = await renderInMain(SummaryHarness, { errors });
		const list = screen.getByRole('alert').element().querySelector('ul')!;
		for (const { message } of errors) {
			const box = screen.getByRole('link', { name: message }).element().getBoundingClientRect();
			expect(box.height, message).toBeGreaterThanOrEqual(44);
			expect(box.width, message).toBe(list.getBoundingClientRect().width);
		}
	});

	it('moves the focus to the first field its errors name, and again for the next refusal', async () => {
		const screen = await renderInMain(SummaryHarness, { errors });
		await expect.element(screen.getByLabelText('email')).toHaveFocus();
		await screen.rerender({ errors: [errors[1]] });
		await expect.element(screen.getByLabelText('phone')).toHaveFocus();
	});

	it('takes the focus itself when no error names a field of the page', async () => {
		const screen = await renderInMain(SummaryHarness, {
			errors: [{ message: 'Try again later.' }, { field: 'gone', message: 'Enter a name' }]
		});
		await expect.element(screen.getByRole('alert')).toHaveFocus();
	});

	it('its link focuses the field and adds no history entry, so Back still closes a sheet', async () => {
		const screen = await renderInMain(SummaryHarness, { errors });
		const entries = history.length;
		await screen.getByRole('link', { name: 'Enter a phone number' }).click();
		await expect.element(screen.getByLabelText('phone')).toHaveFocus();
		expect(history.length).toBe(entries);
		expect(location.hash).toBe('');
	});

	it('a link to a field that takes no focus keeps the focus, and leads nowhere', async () => {
		const screen = await renderInMain(SummaryHarness, { errors });
		const entries = history.length;
		(screen.getByLabelText('phone').element() as HTMLInputElement).disabled = true;
		const link = screen.getByRole('link', { name: 'Enter a phone number' });
		await link.click();
		await expect.element(link).toHaveFocus();
		expect(history.length).toBe(entries);
		expect(location.hash).toBe('');
	});
});
