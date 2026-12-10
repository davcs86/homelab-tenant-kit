import { converter, parse, wcagContrast, type Rgb } from 'culori';
import { afterEach, describe, expect, it } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import AppShellHarness from './fixtures/AppShellHarness.svelte';
import CheckboxHarness from './fixtures/CheckboxHarness.svelte';
import CollapsibleHarness from './fixtures/CollapsibleHarness.svelte';
import DialogHarness from './fixtures/DialogHarness.svelte';
import LabelHarness from './fixtures/LabelHarness.svelte';
import RadioGroupHarness from './fixtures/RadioGroupHarness.svelte';
import SheetHarness from './fixtures/SheetHarness.svelte';
import SwitchHarness from './fixtures/SwitchHarness.svelte';
import TableHarness from './fixtures/TableHarness.svelte';
import TabsHarness from './fixtures/TabsHarness.svelte';
import TextareaHarness from './fixtures/TextareaHarness.svelte';
import ToggleGroupHarness from './fixtures/ToggleGroupHarness.svelte';

const rgb = converter('rgb');

/** The first opaque background behind `el`, where an outline drawn outside it lands. */
function backdrop(el: Element): Rgb {
	for (let node = el.parentElement; node; node = node.parentElement) {
		const color = rgb(parse(getComputedStyle(node).backgroundColor))!;
		if ((color.alpha ?? 1) === 1) return color;
	}
	return rgb(parse(getComputedStyle(document.documentElement).backgroundColor))!;
}

/** The focus indicator's colour as the eye sees it: composited over its backdrop. */
function indicatorContrast(el: HTMLElement): number {
	el.focus({ focusVisible: true } as FocusOptions);
	expect(el.matches(':focus-visible'), 'focus-visible').toBe(true);
	const style = getComputedStyle(el);
	expect(style.outlineStyle, 'outline style').not.toBe('none');
	expect(parseFloat(style.outlineWidth), 'outline width').toBeGreaterThanOrEqual(2);
	const under = backdrop(el);
	const over = rgb(parse(style.outlineColor))!;
	const a = over.alpha ?? 1;
	const seen: Rgb = {
		mode: 'rgb',
		r: over.r * a + under.r * (1 - a),
		g: over.g * a + under.g * (1 - a),
		b: over.b * a + under.b * (1 - a)
	};
	return wcagContrast(seen, under);
}

/**
 * A text field's focus indicator (the design system's form-control focus): no outline; the border turns --primary,
 * which must meet 3:1 against what is behind the field, and a 3 px ring is added.
 */
function fieldIndicatorContrast(el: HTMLElement): number {
	el.focus({ focusVisible: true } as FocusOptions);
	expect(el.matches(':focus-visible'), 'focus-visible').toBe(true);
	const style = getComputedStyle(el);
	expect(style.outlineStyle, 'outline style').toBe('none');
	expect(style.boxShadow, 'ring').toContain('0px 0px 0px 3px');
	const primary = getComputedStyle(document.documentElement).getPropertyValue('--primary').trim();
	expect(style.borderTopColor, 'border').toBe(primary);
	return wcagContrast(rgb(parse(style.borderTopColor))!, backdrop(el));
}

afterEach(() => {
	delete document.documentElement.dataset.theme;
});

describe('focus indicators meet 3:1 as rendered', () => {
	for (const theme of ['light', 'dark']) {
		it(`${theme}: every control, the fields' border, the dialog and sheet close buttons`, async () => {
			document.documentElement.dataset.theme = theme;
			const shell = await render(AppShellHarness, { user: { username: 'test-user' } });
			const inputs = await render(LabelHarness, {});
			const table = await render(TableHarness, {});
			const dialog = await render(DialogHarness, {});
			const textarea = await render(TextareaHarness, {});
			const checkbox = await render(CheckboxHarness, {});
			const radio = await render(RadioGroupHarness, {});
			const toggle = await render(SwitchHarness, {});
			const tabs = await render(TabsHarness, {});
			const chips = await render(ToggleGroupHarness, {});
			const collapsible = await render(CollapsibleHarness, {});
			const sheet = await render(SheetHarness, {});
			const fields: [string, HTMLElement][] = [
				['input', inputs.getByLabelText('Name').element() as HTMLElement],
				['textarea', textarea.getByLabelText('Notes').element() as HTMLElement]
			];
			for (const [name, el] of fields) {
				expect(fieldIndicatorContrast(el), name).toBeGreaterThanOrEqual(3);
			}
			const el = (locator: { element(): Element }) => locator.element() as HTMLElement;
			const targets: [string, HTMLElement][] = [
				['menu trigger', el(shell.getByRole('button', { name: /Account menu/ }))],
				['table region', el(table.getByRole('region', { name: 'Fruit' }))],
				['button', el(dialog.getByRole('button', { name: 'Open' }))],
				['checkbox', el(checkbox.getByRole('checkbox', { name: 'Email me' }))],
				['radio', el(radio.getByRole('radio', { name: 'Light' }))],
				['switch', el(toggle.getByRole('switch', { name: 'Reports' }))],
				['tab', el(tabs.getByRole('tab', { name: 'Weight' }))],
				['chip', el(chips.getByRole('button', { name: 'Read' }))],
				['summary', collapsible.getByText('Details').element().closest('summary')!],
				['sheet trigger', el(sheet.getByRole('button', { name: 'Add a note' }))]
			];
			for (const [name, target] of targets) {
				expect(indicatorContrast(target), name).toBeGreaterThanOrEqual(3);
			}
			await dialog.getByRole('button', { name: 'Open' }).click();
			const close = page.getByRole('dialog').getByRole('button', { name: 'Close' });
			await expect.element(close).toBeVisible();
			expect(
				indicatorContrast(close.element() as HTMLElement),
				'dialog close'
			).toBeGreaterThanOrEqual(3);
			await userEvent.keyboard('{Escape}');
			await sheet.getByRole('button', { name: 'Add a note' }).click();
			const sheetClose = page.getByRole('dialog', { name: 'New note' }).getByRole('button', {
				name: 'Close'
			});
			await expect.element(sheetClose).toBeVisible();
			expect(
				indicatorContrast(sheetClose.element() as HTMLElement),
				'sheet close'
			).toBeGreaterThanOrEqual(3);
			await userEvent.keyboard('{Escape}');
		});
	}
});
