import { afterEach, describe, expect, it, vi } from 'vitest';
import { cdp, page, userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';
import { EmptyState, FormErrorSummary, Input, Spinner, toast } from '../src/lib/index.js';
import { expectNoAxeViolations } from './axe.js';
import AlertDialogHarness from './fixtures/AlertDialogHarness.svelte';
import AlertHarness from './fixtures/AlertHarness.svelte';
import AppShellHarness from './fixtures/AppShellHarness.svelte';
import BadgesHarness from './fixtures/BadgesHarness.svelte';
import ButtonLabelHarness from './fixtures/ButtonLabelHarness.svelte';
import CheckboxLabelHarness from './fixtures/CheckboxLabelHarness.svelte';
import ButtonsHarness from './fixtures/ButtonsHarness.svelte';
import CardHarness from './fixtures/CardHarness.svelte';
import CheckboxHarness from './fixtures/CheckboxHarness.svelte';
import CollapsibleHarness from './fixtures/CollapsibleHarness.svelte';
import CollapsibleLabelHarness from './fixtures/CollapsibleLabelHarness.svelte';
import DialogHarness from './fixtures/DialogHarness.svelte';
import DisabledHarness from './fixtures/DisabledHarness.svelte';
import EmptyStateHarness from './fixtures/EmptyStateHarness.svelte';
import FieldHarness from './fixtures/FieldHarness.svelte';
import LabelHarness from './fixtures/LabelHarness.svelte';
import FieldsetWidthHarness from './fixtures/FieldsetWidthHarness.svelte';
import PageHeaderHarness from './fixtures/PageHeaderHarness.svelte';
import ProgressHarness from './fixtures/ProgressHarness.svelte';
import RadioGroupHarness from './fixtures/RadioGroupHarness.svelte';
import RadioLabelHarness from './fixtures/RadioLabelHarness.svelte';
import SeparatorHarness from './fixtures/SeparatorHarness.svelte';
import SheetHarness from './fixtures/SheetHarness.svelte';
import SizesHarness from './fixtures/SizesHarness.svelte';
import SwitchHarness from './fixtures/SwitchHarness.svelte';
import TableHarness from './fixtures/TableHarness.svelte';
import TabsHarness from './fixtures/TabsHarness.svelte';
import TabsLabelHarness from './fixtures/TabsLabelHarness.svelte';
import TextareaHarness from './fixtures/TextareaHarness.svelte';
import ToasterHarness from './fixtures/ToasterHarness.svelte';
import ToggleGroupHarness from './fixtures/ToggleGroupHarness.svelte';
import ToggleHarness from './fixtures/ToggleHarness.svelte';
import ToggleLinksHarness from './fixtures/ToggleLinksHarness.svelte';
import { renderInMain, settled } from './render.js';

const token = (name: string) =>
	getComputedStyle(document.documentElement).getPropertyValue(name).trim();

const style = (el: Element) => getComputedStyle(el);

/** Every interactive part is a target of at least 44 x 44 px (or the size the design system gives it). */
function expectTarget(el: Element, name: string, minHeight = 44, minWidth = 44): void {
	const { width, height } = el.getBoundingClientRect();
	expect(height, `${name}: height`).toBeGreaterThanOrEqual(minHeight);
	expect(width, `${name}: width`).toBeGreaterThanOrEqual(minWidth);
}

/** Runs `check` in the light and the dark theme. */
async function inBothThemes(check: () => void | Promise<void>): Promise<void> {
	const root = document.documentElement;
	try {
		for (const theme of ['light', 'dark']) {
			root.dataset.theme = theme;
			await check();
		}
	} finally {
		delete root.dataset.theme;
	}
}

/** Emulates the device's motion preference; '' restores the default. */
async function motion(value: 'reduce' | 'no-preference' | ''): Promise<void> {
	await cdp().send('Emulation.setEmulatedMedia', {
		features: [{ name: 'prefers-reduced-motion', value }]
	});
}

/**
 * The border width the stylesheet gives `el`. Chromium draws a 1.5 px border snapped to whole device pixels, so the
 * computed width cannot show it; the rule that applies to the element can.
 */
function declaredBorderWidths(el: Element): string[] {
	const rules = (list: CSSRuleList): CSSRule[] =>
		[...list].flatMap((rule) =>
			'cssRules' in rule && !(rule instanceof CSSStyleRule)
				? rules((rule as CSSGroupingRule).cssRules)
				: [rule]
		);
	return [...document.styleSheets]
		.flatMap((sheet) => rules(sheet.cssRules))
		.filter((rule): rule is CSSStyleRule => rule instanceof CSSStyleRule)
		.filter((rule) => rule.style.borderWidth && el.matches(rule.selectorText))
		.map((rule) => rule.style.borderWidth);
}

/** A checkbox's or a radio's row: whether its words stand beside the box, and how many lines the last one takes. */
function wordsOf(row: HTMLElement) {
	const words = row.lastElementChild!;
	const name = row.querySelector('[id$="-label"]') ?? words;
	const word = document.createRange();
	const text = [...name.childNodes].find((n) => n instanceof Text && n.data.trim()) as Text;
	word.setStart(text, text.data.trimEnd().lastIndexOf(' ') + 1);
	word.setEnd(text, text.length);
	const beside =
		words.getBoundingClientRect().left >= row.firstElementChild!.getBoundingClientRect().right;
	return { row, beside, lines: new Set([...word.getClientRects()].map((r) => r.top)).size };
}

afterEach(async () => {
	await motion('');
});

describe('Button', () => {
	it('a label wider than its place wraps in the button, and one that fits keeps its line', async () => {
		await renderInMain(ButtonLabelHarness, {});
		const root = document.documentElement;
		const at = (id: string) => {
			const place = page.getByTestId(id).element();
			const button = place.querySelector<HTMLElement>('button, a')!;
			const text = document.createRange();
			// The words alone: a chip that is on has its check before them.
			text.selectNode([...button.childNodes].find((n) => n.textContent!.trim())!);
			const lines = new Set([...text.getClientRects()].map((r) => Math.round(r.top))).size;
			return { place, button, lines, box: button.getBoundingClientRect() };
		};
		try {
			await page.viewport(360, 800);
			for (const id of ['column', 'form', 'link', 'row']) {
				const { lines, box } = at(id);
				expect(lines, id).toBe(1);
				expect(box.height, id).toBe(48);
			}
			for (const id of ['toggle', 'chip', 'chip link']) {
				const { lines, box } = at(id);
				expect(lines, id).toBe(1);
				expect(box.height, id).toBe(44);
			}
			root.style.fontSize = '200%';
			for (const id of ['column', 'form', 'link', 'toggle', 'chip', 'chip link']) {
				const { place, button, lines, box } = at(id);
				expect(lines, id).toBeGreaterThan(1);
				expect(box.right, id).toBeLessThanOrEqual(place.getBoundingClientRect().right);
				expect(button.scrollWidth, id).toBeLessThanOrEqual(button.clientWidth);
				expect(style(button).textAlign, id).toBe('center');
			}
			expect(document.scrollingElement!.scrollWidth).toBe(360);
		} finally {
			root.style.fontSize = '';
			await page.viewport(414, 896);
		}
	});

	it('renders each variant from tokens, clicks, and disables', async () => {
		const onclick = vi.fn();
		const screen = await renderInMain(ButtonsHarness, { onclick });
		const primary = screen.getByRole('button', { name: 'Primary' });
		expect(getComputedStyle(primary.element()).backgroundColor).toBe(token('--primary'));
		expect(getComputedStyle(primary.element()).height).toBe('48px');
		await primary.click();
		expect(onclick).toHaveBeenCalledOnce();
		const destructive = screen.getByRole('button', { name: 'Delete' }).element();
		// The design system's destructive confirm: a card fill, a 1.5 px destructive border and text.
		expect(getComputedStyle(destructive).backgroundColor).toBe(token('--card'));
		expect(getComputedStyle(destructive).borderColor).toBe(token('--destructive'));
		expect(getComputedStyle(destructive).color).toBe(token('--destructive'));
		await expect
			.element(screen.getByRole('link', { name: 'Docs' }))
			.toHaveAttribute('href', '/docs');
		await expectNoAxeViolations('component');

		await screen.rerender({ disabled: true });
		await expect.element(primary).toBeDisabled();
		const docs = screen.getByRole('link', { name: 'Docs' });
		await expect.element(docs).toHaveAttribute('aria-disabled', 'true');
		await expect.element(docs).not.toHaveAttribute('href');
	});
});

describe('Input and Label', () => {
	it('the label names the input, the value binds, and the invalid and disabled states render', async () => {
		const screen = await renderInMain(LabelHarness, {});
		const input = screen.getByLabelText('Name');
		await expect.element(input).toHaveValue('first');
		await input.fill('second');
		await expect.element(screen.getByText('second')).toBeVisible();
		await expectNoAxeViolations('component');

		await screen.rerender({ invalid: true, disabled: true });
		await expect.element(input).toHaveAttribute('aria-invalid', 'true');
		await expect.element(input).toBeDisabled();
		expect(getComputedStyle(input.element()).borderColor).toBe(token('--destructive'));
	});
});

describe('Field', () => {
	it('ties the label, the hint and the error to the control', async () => {
		const screen = await renderInMain(FieldHarness, { hint: 'We never share it.' });
		const input = screen.getByLabelText('Email');
		await expect.element(input).toHaveAccessibleDescription('We never share it.');
		await expect.element(input).not.toHaveAttribute('aria-invalid');
		await expectNoAxeViolations('component');

		await screen.rerender({ error: 'Enter an email address.' });
		await expect.element(input).toHaveAttribute('aria-invalid', 'true');
		await expect
			.element(input)
			.toHaveAccessibleDescription('We never share it. Enter an email address.');
		await expect
			.element(screen.getByText('Enter an email address.'))
			.toHaveAttribute('aria-live', 'polite');
		await expectNoAxeViolations('component');
	});
});

describe('FormErrorSummary', () => {
	it('renders nothing without errors', async () => {
		const screen = await renderInMain(FormErrorSummary, { errors: [] });
		expect(screen.container.querySelector('[data-slot="form-error-summary"]')).toBeNull();
	});

	it('announces the errors and links each to its field; one that names none is plain text', async () => {
		const screen = await renderInMain(FormErrorSummary, {
			errors: [
				{ field: 'email', message: 'Enter an email address.' },
				{ message: 'Try again later.' }
			]
		});
		await expect
			.element(screen.getByRole('alert', { name: 'Check the fields with a message.' }))
			.toBeVisible();
		await expect
			.element(screen.getByRole('link', { name: 'Enter an email address.' }))
			.toHaveAttribute('href', '#email');
		await expect.element(screen.getByText('Try again later.')).toBeVisible();
		await expect
			.element(screen.getByRole('link', { name: 'Try again later.' }))
			.not.toBeInTheDocument();
		await expectNoAxeViolations('component');
	});
});

describe('Card', () => {
	it('renders a titled card', async () => {
		const screen = await renderInMain(CardHarness, {});
		await expect.element(screen.getByRole('heading', { level: 2, name: 'Billing' })).toBeVisible();
		await expect.element(screen.getByText('Your plan')).toBeVisible();
		await expectNoAxeViolations('component');
	});
});

describe('Dialog', () => {
	it('opens from its trigger, is named by its title, closes on Escape and returns focus', async () => {
		const screen = await renderInMain(DialogHarness, {});
		const trigger = screen.getByRole('button', { name: 'Open' });
		await trigger.click();
		const dialog = page.getByRole('dialog', { name: 'Settings' });
		await expect.element(dialog).toBeVisible();
		await expect.element(dialog).toHaveAccessibleDescription('Change your settings.');
		await expect.element(dialog.getByRole('button', { name: 'Close' })).toBeVisible();
		await expectNoAxeViolations('component');
		await userEvent.keyboard('{Escape}');
		await expect.element(dialog).not.toBeInTheDocument();
		await expect.element(trigger).toHaveFocus();
	});
});

describe('Table', () => {
	it('is a named, keyboard-scrollable region with column headers', async () => {
		const screen = await renderInMain(TableHarness, {});
		const region = screen.getByRole('region', { name: 'Fruit' });
		await expect.element(region).toHaveAttribute('tabindex', '0');
		await expect.element(screen.getByRole('table', { name: 'Fruit in stock' })).toBeVisible();
		await expect
			.element(screen.getByRole('columnheader', { name: 'Count' }))
			.toHaveAttribute('scope', 'col');
		await expect.element(screen.getByRole('cell', { name: 'Apple' })).toBeVisible();
		await expectNoAxeViolations('component');
	});
});

describe('Badge', () => {
	it('renders each variant', async () => {
		const screen = await renderInMain(BadgesHarness, {});
		for (const name of ['Default', 'Secondary', 'Outline', 'Destructive']) {
			await expect.element(screen.getByText(name)).toBeVisible();
		}
		await expectNoAxeViolations('component');
	});
});

describe('Alert', () => {
	it('a default alert is a status, a destructive one an alert', async () => {
		const screen = await renderInMain(AlertHarness, {});
		await expect
			.element(screen.getByRole('status'))
			.toHaveTextContent('Heads up Something happened.');
		await expectNoAxeViolations('component');
		await screen.rerender({ variant: 'destructive' });
		await expect
			.element(screen.getByRole('alert'))
			.toHaveTextContent('Heads up Something happened.');
		await expectNoAxeViolations('component');
	});
});

describe('Spinner', () => {
	it('is a labelled status', async () => {
		const screen = await renderInMain(Spinner, { label: 'Loading reports' });
		await expect.element(screen.getByRole('status')).toHaveTextContent('Loading reports');
		await expectNoAxeViolations('component');
	});
});

describe('Toaster', () => {
	it('shows a toast', async () => {
		await render(ToasterHarness);
		toast.success('Saved');
		await expect.element(page.getByText('Saved')).toBeVisible();
		await expectNoAxeViolations('component');
		toast.dismiss();
	});
});

describe('PageHeader', () => {
	it('renders the title, the description and the actions', async () => {
		const screen = await renderInMain(PageHeaderHarness, {});
		await expect.element(screen.getByRole('heading', { level: 1, name: 'Reports' })).toBeVisible();
		await expect.element(screen.getByText('Every report')).toBeVisible();
		await expect.element(screen.getByRole('button', { name: 'New report' })).toBeVisible();
		await expectNoAxeViolations('component');
	});

	it('breaks a long single-word title at 200 % text on a phone, rather than scroll sideways', async () => {
		// An app's name as a home page's title: one word wider than a 390 px screen at 200 % text.
		const screen = await renderInMain(PageHeaderHarness, { title: 'happybabytracker' });
		const heading = screen.getByRole('heading', { level: 1, name: 'happybabytracker' }).element();
		const main = heading.closest('main')!;
		const root = document.documentElement;
		try {
			await page.viewport(390, 844);
			root.style.fontSize = '200%';
			expect(heading.getBoundingClientRect().right).toBeLessThanOrEqual(
				main.getBoundingClientRect().right
			);
			expect(heading.scrollWidth).toBe(heading.clientWidth);
			expect(document.scrollingElement!.scrollWidth).toBeLessThanOrEqual(window.innerWidth);
		} finally {
			root.style.fontSize = '';
			await page.viewport(414, 896);
		}
	});
});

describe('AppShell', () => {
	it('without a user: the app name, the navigation and the content, no user menu', async () => {
		const screen = await render(AppShellHarness, {});
		await expect
			.element(screen.getByRole('link', { name: 'Reports' }).first())
			.toHaveAttribute('href', '/');
		await expect
			.element(
				screen.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Reports' })
			)
			.toBeVisible();
		await expect.element(screen.getByRole('main')).toHaveTextContent('Page body');
		await expect
			.element(screen.getByRole('button', { name: /Account menu/ }))
			.not.toBeInTheDocument();
		await expectNoAxeViolations('component');
	});

	it('the skip link moves to the content', async () => {
		const screen = await render(AppShellHarness, {});
		await userEvent.tab();
		const skip = screen.getByRole('link', { name: 'Skip to content' });
		await expect.element(skip).toHaveFocus();
		await expect.element(skip).toHaveAttribute('href', '#main');
	});

	it('the user menu opens from the keyboard and signs out', async () => {
		const onSignOut = vi.fn();
		const screen = await render(AppShellHarness, { user: { username: 'test-user' }, onSignOut });
		const trigger = screen.getByRole('button', { name: 'Account menu for test-user' });
		trigger.element().focus();
		await userEvent.keyboard('{Enter}');
		const item = page.getByRole('menuitem', { name: 'Sign out' });
		await expect.element(item).toBeVisible();
		await expectNoAxeViolations('component');
		await userEvent.keyboard('{Enter}');
		expect(onSignOut).toHaveBeenCalledOnce();
	});
});

describe('the design system sizes of the existing components', () => {
	it('Button: 48 px controls at 15/600 and radius 12; lg 56 at 16 and radius 14; xl 52; icon 48 x 48; toast 44', async () => {
		const screen = await renderInMain(SizesHarness, {});
		const button = (name: string) => screen.getByRole('button', { name }).element();
		await inBothThemes(() => {
			for (const name of ['Default', 'Small', 'Secondary', 'Outline', 'Ghost', 'Delete', 'Link']) {
				expect(style(button(name)).height, name).toBe('48px');
				expect(style(button(name)).fontSize, name).toBe('15px');
				expect(style(button(name)).fontWeight, name).toBe('600');
				expectTarget(button(name), name, 48);
			}
			expect(style(button('Default')).borderTopLeftRadius).toBe('12px');
			expect(style(button('Large')).height).toBe('56px');
			expect(style(button('Large')).fontSize).toBe('16px');
			expect(style(button('Large')).borderTopLeftRadius).toBe('14px');
			expect(style(button('Extra large')).height).toBe('52px');
			expect(style(button('Edit')).height).toBe('48px');
			expect(style(button('Edit')).width).toBe('48px');
			expect(style(button('Undo')).height).toBe('44px');
			expectTarget(button('Undo'), 'toast');
		});
	});

	it('Button: each kept v1.1 variant draws a design system look from tokens', async () => {
		const screen = await renderInMain(SizesHarness, {});
		const button = (name: string) => style(screen.getByRole('button', { name }).element());
		await inBothThemes(() => {
			expect(button('Default').backgroundColor).toBe(token('--primary'));
			expect(button('Default').color).toBe(token('--primary-foreground'));
			for (const name of ['Secondary', 'Outline']) {
				expect(button(name).backgroundColor, name).toBe(token('--card'));
				expect(button(name).borderColor, name).toBe(token('--border'));
				expect(button(name).color, name).toBe(token('--foreground'));
			}
			expect(
				declaredBorderWidths(screen.getByRole('button', { name: 'Delete' }).element())
			).toContain('1.5px');
			expect(button('Delete').borderColor).toBe(token('--destructive'));
			expect(button('Ghost').color).toBe(token('--primary'));
			expect(button('Link').color).toBe(token('--primary-ink'));
			expect(button('Undo').color).toBe(token('--toast-link'));
		});
	});

	it('Input: 48 px, 16 px text, radius 8; focus turns the border primary and adds a 3 px ring, no outline', async () => {
		const screen = await renderInMain(LabelHarness, {});
		const input = screen.getByLabelText('Name').element() as HTMLInputElement;
		expect(style(input).height).toBe('48px');
		expect(style(input).fontSize).toBe('16px');
		expect(style(input).borderTopLeftRadius).toBe('8px');
		input.focus({ focusVisible: true } as FocusOptions);
		expect(style(input).outlineStyle).toBe('none');
		expect(style(input).borderColor).toBe(token('--primary'));
		expect(style(input).boxShadow).toContain('0px 0px 0px 3px');
	});

	it('Label 13.5/600; Field hint 12.5/400 and error 12.5/600, 6 px between label and control', async () => {
		const screen = await renderInMain(FieldHarness, {
			hint: 'We never share it.',
			error: 'Enter an email address.'
		});
		const label = screen.getByText('Email').element();
		expect(style(label).fontSize).toBe('13.5px');
		expect(style(label).fontWeight).toBe('600');
		const hint = screen.getByText('We never share it.').element();
		expect(style(hint).fontSize).toBe('12.5px');
		expect(style(hint).fontWeight).toBe('400');
		expect(style(hint).color).toBe(token('--muted-foreground'));
		const error = screen.getByText('Enter an email address.').element();
		expect(style(error).fontSize).toBe('12.5px');
		expect(style(error).fontWeight).toBe('600');
		expect(style(error).color).toBe(token('--destructive'));
		expect(style(label.parentElement!).rowGap).toBe('6px');
	});

	it('FormErrorSummary speaks at 13.5 px in a radius 12 box', async () => {
		const screen = await renderInMain(FormErrorSummary, {
			errors: [{ message: 'Try again later.' }]
		});
		const summary = screen.getByRole('alert').element();
		expect(style(summary).fontSize).toBe('13.5px');
		expect(style(summary).borderTopLeftRadius).toBe('12px');
	});

	it('Card: 1 px border, card fill, 15 px text; radius by tier, 16 by default, 14 summary, 12 item', async () => {
		const screen = await renderInMain(SizesHarness, {});
		const card = (id: string) => style(screen.getByTestId(id).element());
		expect(card('section').borderTopLeftRadius).toBe('16px');
		expect(card('summary').borderTopLeftRadius).toBe('14px');
		expect(card('item').borderTopLeftRadius).toBe('12px');
		expect(card('section').borderTopWidth).toBe('1px');
		expect(card('section').backgroundColor).toBe(token('--card'));
		expect(card('section').fontSize).toBe('15px');
		expect(card('section').boxShadow).toBe('none');
	});

	it('Badge: 24 px, 12/600, a pill with a border, muted text on the card, no colour of its own', async () => {
		const screen = await renderInMain(BadgesHarness, {});
		await inBothThemes(() => {
			for (const name of ['Default', 'Secondary', 'Outline', 'Destructive']) {
				const badge = style(screen.getByText(name).element());
				expect(badge.height, name).toBe('24px');
				expect(badge.fontSize, name).toBe('12px');
				expect(badge.fontWeight, name).toBe('600');
				expect(badge.borderTopLeftRadius, name).toBe('99px');
				expect(badge.color, name).toBe(token('--muted-foreground'));
				expect(badge.backgroundColor, name).toBe(token('--card'));
			}
		});
	});

	it('Alert: a status has a 1 px border, an error a 1.5 px foreground border; radius 12, 13.5 px', async () => {
		const screen = await renderInMain(AlertHarness, {});
		const status = style(screen.getByRole('status').element());
		expect(status.borderTopWidth).toBe('1px');
		expect(status.borderColor).toBe(token('--border'));
		expect(status.borderTopLeftRadius).toBe('12px');
		expect(status.fontSize).toBe('13.5px');
		await screen.rerender({ variant: 'destructive' });
		const alert = style(screen.getByRole('alert').element());
		expect(declaredBorderWidths(screen.getByRole('alert').element())).toContain('1.5px');
		expect(alert.borderColor).toBe(token('--foreground'));
		expect(alert.backgroundColor).toBe(token('--background'));
	});
});

describe('AlertDialog', () => {
	it('is a named alertdialog; Cancel and Escape close it and focus returns to the trigger', async () => {
		const onconfirm = vi.fn();
		const screen = await renderInMain(AlertDialogHarness, { onconfirm });
		const trigger = screen.getByRole('button', { name: 'Revoke' });
		await trigger.click();
		const dialog = page.getByRole('alertdialog', { name: 'Revoke this token?' });
		await expect.element(dialog).toBeVisible();
		await expect.element(dialog).toHaveAccessibleDescription('Anything using it stops working.');
		await inBothThemes(() => {
			for (const name of ['Keep it', 'Revoke token']) {
				expectTarget(dialog.getByRole('button', { name }).element(), name, 48);
			}
		});
		await expectNoAxeViolations('component');
		await userEvent.keyboard('{Escape}');
		await expect.element(dialog).not.toBeInTheDocument();
		await expect.element(trigger).toHaveFocus();

		await trigger.click();
		await dialog.getByRole('button', { name: 'Keep it' }).click();
		await expect.element(dialog).not.toBeInTheDocument();
		await expect.element(trigger).toHaveFocus();
		expect(onconfirm).not.toHaveBeenCalled();

		await trigger.click();
		await dialog.getByRole('button', { name: 'Revoke token' }).click();
		expect(onconfirm).toHaveBeenCalledOnce();
	});
});

describe('Sheet', () => {
	it('opens from the bottom with the design system anatomy, closes on Escape and returns focus', async () => {
		const screen = await renderInMain(SheetHarness, {});
		const trigger = screen.getByRole('button', { name: 'Add a note' });
		await trigger.click();
		const sheet = page.getByRole('dialog', { name: 'New note' });
		await expect.element(sheet).toBeVisible();
		await expect.element(sheet).toHaveAccessibleDescription('Write it, then save.');
		const panel = sheet.element();
		expect(panel.getAttribute('data-side')).toBe('bottom');
		expect(style(panel).maxWidth).toBe('480px');
		expect(parseFloat(style(panel).maxHeight)).toBeCloseTo(window.innerHeight * 0.92, 0);
		expect(style(panel).borderTopLeftRadius).toBe('20px');
		expect(style(panel).borderBottomLeftRadius).toBe('0px');
		expect(style(panel).backgroundColor).toBe(token('--card'));
		expect(style(panel.querySelector('[data-slot="sheet-handle"]')!).width).toBe('36px');
		expect(panel.querySelector('[data-slot="sheet-handle"]')!.getAttribute('aria-hidden')).toBe(
			'true'
		);
		const title = sheet.getByRole('heading', { name: 'New note' }).element();
		expect(style(title).fontSize).toBe('18px');
		expect(style(title).fontWeight).toBe('600');
		await inBothThemes(() => {
			expectTarget(sheet.getByRole('button', { name: 'Close' }).element(), 'Close');
			for (const name of ['Save', 'Cancel']) {
				expect(style(sheet.getByRole('button', { name }).element()).height, name).toBe('56px');
			}
		});
		await expectNoAxeViolations('component');
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(trigger).toHaveFocus();

		await trigger.click();
		await sheet.getByRole('button', { name: 'Close' }).click();
		await expect.element(sheet).not.toBeInTheDocument();
		await expect.element(trigger).toHaveFocus();
	});

	it('puts its actions side by side at equal width from a 340 px screen, and stacks them below it or at 200 % text', async () => {
		const screen = await renderInMain(SheetHarness, {});
		await screen.getByRole('button', { name: 'Add a note' }).click();
		const sheet = page.getByRole('dialog', { name: 'New note' });
		await expect.element(sheet).toBeVisible();
		await settled(sheet.element());
		const box = (name: string) =>
			sheet.getByRole('button', { name }).element().getBoundingClientRect();
		const root = document.documentElement;
		try {
			for (const [width, text, sideBySide] of [
				[390, '', true],
				[340, '', true],
				[339, '', false],
				[390, '200%', false]
			] as const) {
				await page.viewport(width, 844);
				root.style.fontSize = text;
				const [save, cancel] = [box('Save'), box('Cancel')];
				const at = `${width} px, text ${text || '100%'}`;
				if (sideBySide) {
					expect(cancel.top, at).toBe(save.top);
					expect(cancel.width, at).toBe(save.width);
					expect(cancel.left, at).toBeGreaterThan(save.right);
				} else {
					expect(cancel.top, at).toBeGreaterThan(save.bottom);
					expect(cancel.width, at).toBe(save.width);
				}
				const panel = sheet.element();
				expect(panel.scrollWidth, at).toBe(panel.clientWidth);
			}
		} finally {
			root.style.fontSize = '';
			await page.viewport(414, 896);
		}
		await userEvent.keyboard('{Escape}');
	});

	it('a right sheet runs the height of the screen', async () => {
		const screen = await renderInMain(SheetHarness, { side: 'right' });
		await screen.getByRole('button', { name: 'Add a note' }).click();
		const sheet = page.getByRole('dialog', { name: 'New note' });
		await expect.element(sheet).toBeVisible();
		const panel = sheet.element();
		await settled(panel);
		expect(panel.getAttribute('data-side')).toBe('right');
		expect(panel.getBoundingClientRect().height).toBe(window.innerHeight);
		expect(panel.querySelector('[data-slot="sheet-handle"]')).toBeNull();
		await userEvent.keyboard('{Escape}');
	});

	it('moves only when the user allows motion', async () => {
		await motion('no-preference');
		const screen = await renderInMain(SheetHarness, {});
		const trigger = screen.getByRole('button', { name: 'Add a note' });
		await trigger.click();
		let panel = page.getByRole('dialog', { name: 'New note' });
		await expect.element(panel).toBeVisible();
		expect(style(panel.element()).animationName).not.toBe('none');
		await userEvent.keyboard('{Escape}');
		await expect.element(panel).not.toBeInTheDocument();

		await motion('reduce');
		await trigger.click();
		panel = page.getByRole('dialog', { name: 'New note' });
		await expect.element(panel).toBeVisible();
		expect(style(panel.element()).animationName).toBe('none');
		expect(style(panel.element()).transitionDuration).toBe('0s');
		const overlay = document.querySelector('[data-slot="sheet-overlay"]')!;
		expect(style(overlay).animationName).toBe('none');
		await userEvent.keyboard('{Escape}');
	});
});

describe('Checkbox', () => {
	it('puts its words under the box where a word does not fit beside it, rather than break the word', async () => {
		await renderInMain(CheckboxLabelHarness, {});
		const root = document.documentElement;
		const at = (id: string) => wordsOf(page.getByTestId(id).element().querySelector('label')!);
		try {
			for (const [width, text, beside] of [
				[320, '', true],
				[360, '200%', false],
				[320, '200%', false]
			] as const) {
				await page.viewport(width, 800);
				root.style.fontSize = text;
				for (const id of ['label', 'description'])
					expect(at(id), `${id} at ${width} px ${text}`).toMatchObject({ beside, lines: 1 });
				// Only a word wider than the whole row breaks, and the row keeps the width of its place.
				const { row, lines } = at('too long');
				expect(lines > 1).toBe(text !== '');
				expect(row.clientWidth).toBe(at('label').row.clientWidth);
				expect(document.scrollingElement!.scrollWidth).toBe(width);
				// A box under the words of the row before it stays apart from them.
				const next = at('description').row.firstElementChild!.getBoundingClientRect().top;
				const last = at('label').row.lastElementChild!.getBoundingClientRect().bottom;
				expect(next - last).toBeGreaterThanOrEqual(16);
			}
		} finally {
			root.style.fontSize = '';
			await page.viewport(414, 896);
		}
	});

	it('is a native checkbox in a 44 px row whose label is the target; Space toggles it', async () => {
		const screen = await renderInMain(CheckboxHarness, {});
		const email = screen.getByRole('checkbox', { name: 'Email me' });
		const input = email.element() as HTMLInputElement;
		expect(input.tagName).toBe('INPUT');
		expect(input.type).toBe('checkbox');
		expect(style(input).width).toBe('20px');
		expect(style(input).borderTopLeftRadius).toBe('4px');
		await inBothThemes(() => {
			expectTarget(input.closest('label')!, 'checkbox row', 44, 44);
		});
		await expect.element(email).not.toBeChecked();
		await screen.getByText('Email me').click();
		await expect.element(email).toBeChecked();
		await expect.element(screen.getByText('on')).toBeVisible();
		expect(style(input).backgroundColor).toBe(token('--primary'));
		expect(style(input.parentElement!.querySelector('svg')!).display).not.toBe('none');
		input.focus();
		await userEvent.keyboard(' ');
		await expect.element(email).not.toBeChecked();
		await expect.element(screen.getByText('off')).toBeVisible();

		const sms = screen.getByRole('checkbox', { name: 'Text me' }).element() as HTMLInputElement;
		expect(sms.indeterminate).toBe(true);
		await expect.element(screen.getByRole('checkbox', { name: 'Post' })).toBeVisible();
		await expectNoAxeViolations('component');
	});

	it('posts as a plain form field, so a page without JavaScript sends the same', async () => {
		const screen = await renderInMain(CheckboxHarness, {});
		await screen.getByText('Email me').click();
		const form = screen.getByRole('form', { name: 'Notify' }).element() as HTMLFormElement;
		expect(new FormData(form).getAll('notify')).toEqual(['email']);
	});
});

describe('Fieldset', () => {
	it('keeps its controls and its legend inside the card, at 200 % text too', async () => {
		await renderInMain(FieldsetWidthHarness, {});
		const root = document.documentElement;
		const card = document.querySelector('[data-slot="card-content"]')!;
		const padding = () => parseFloat(style(card).paddingRight);
		try {
			for (const [width, text] of [
				[320, ''],
				[360, '200%'],
				[320, '200%']
			] as const) {
				await page.viewport(width, 800);
				root.style.fontSize = text;
				const edge = card.getBoundingClientRect().right - padding();
				for (const el of card.querySelectorAll('fieldset, legend, input[type="date"], label'))
					expect(
						el.getBoundingClientRect().right,
						`${el.tagName} ${el.textContent!.trim()} at ${width} px ${text}`
					).toBeLessThanOrEqual(edge + 0.5);
				expect(document.scrollingElement!.scrollWidth).toBe(width);
			}
		} finally {
			root.style.fontSize = '';
			await page.viewport(414, 896);
		}
	});
});

describe('Input', () => {
	it('shows its whole date on lines of its own where it does not fit, inside its place', async () => {
		await renderInMain(FieldsetWidthHarness, {});
		const root = document.documentElement;
		const field = document.querySelector<HTMLInputElement>('input[type="date"]')!;
		try {
			for (const type of ['date', 'time', 'datetime-local', 'month', 'week']) {
				field.type = type;
				for (const [width, text, lines] of [
					[360, '', 1],
					[320, '200%', type === 'time' ? 1 : 2]
				] as const) {
					await page.viewport(width, 800);
					root.style.fontSize = text;
					const { paddingTop, lineHeight, borderTopWidth } = getComputedStyle(field);
					const [padding, line, border] = [paddingTop, lineHeight, borderTopWidth].map(parseFloat);
					const what = `${type} at ${width} px ${text}`;
					// The rest of a line that is cut off would leave the field at the height of one line.
					if (lines === 1) expect(field.offsetHeight, what).toBe(text ? 96 : 48);
					else expect(field.offsetHeight, what).toBeGreaterThan(2 * (line + border + padding) - 1);
					expect(padding, what).toBeGreaterThanOrEqual(6);
					expect(document.scrollingElement!.scrollWidth, what).toBe(width);
				}
			}
		} finally {
			root.style.fontSize = '';
			await page.viewport(414, 896);
		}
	});

	it('has the 44 px that a class gives it for a narrow field, for a date too, which still grows', async () => {
		const root = document.documentElement;
		try {
			for (const type of ['text', 'date'] as const) {
				const screen = await renderInMain(Input, {
					type,
					class: 'h-11',
					style: 'width: 176px',
					'aria-label': type
				});
				const field = screen.getByLabelText(type).element() as HTMLInputElement;
				expect(field.offsetHeight, type).toBe(44);
				root.style.fontSize = '200%';
				if (type === 'date') expect(field.offsetHeight).toBeGreaterThan(100);
				root.style.fontSize = '';
			}
		} finally {
			root.style.fontSize = '';
		}
	});
});

describe('RadioGroup', () => {
	it('puts its words under the radio where a word does not fit beside it, inside its row', async () => {
		const screen = await renderInMain(RadioLabelHarness, {});
		const root = document.documentElement;
		const group = screen.getByRole('group', { name: 'Summary' }).element();
		try {
			for (const [width, text] of [
				[320, ''],
				[390, '200%'],
				[360, '200%'],
				[320, '200%']
			] as const) {
				await page.viewport(width, 800);
				root.style.fontSize = text;
				const [label, described, short] = [...group.querySelectorAll('label')].map(wordsOf);
				for (const { row, beside, lines } of [label, described]) {
					expect(beside, `${width} px ${text}`).toBe(text === '');
					// At 320 px the word is wider than the whole row, and only then it breaks.
					expect(lines, `${width} px ${text}`).toBe(width === 320 && text ? 2 : 1);
					expect(row.offsetWidth).toBe((group as HTMLElement).offsetWidth);
					expect(row.scrollWidth).toBe(row.clientWidth);
				}
				expect(short.beside).toBe(true);
				expect(document.scrollingElement!.scrollWidth).toBe(width);
			}
		} finally {
			root.style.fontSize = '';
			await page.viewport(414, 896);
		}
	});

	it('is a fieldset of native radios in 60 px rows; arrows move the choice', async () => {
		const onValueChange = vi.fn();
		const screen = await renderInMain(RadioGroupHarness, { onValueChange });
		const group = screen.getByRole('group', { name: 'Theme' });
		await expect.element(group).toBeVisible();
		expect(group.element().tagName).toBe('FIELDSET');
		const light = screen.getByRole('radio', { name: 'Light' });
		expect((light.element() as HTMLInputElement).type).toBe('radio');
		expect((light.element() as HTMLInputElement).name).toBe('theme');
		await expect.element(light).toBeChecked();
		await expect.element(light).toHaveAccessibleDescription('Bright background.');
		await inBothThemes(() => {
			for (const name of ['Light', 'Dark', 'Auto']) {
				const row = screen.getByRole('radio', { name }).element().closest('label')!;
				expectTarget(row, `${name} row`, 60);
			}
		});
		const lightRow = light.element().closest('label')!;
		expect(style(lightRow).backgroundColor).toBe(token('--accent'));
		expect(style(lightRow).borderColor).toBe(token('--primary'));
		expect(style(lightRow).borderTopLeftRadius).toBe('12px');

		(light.element() as HTMLInputElement).focus();
		await userEvent.keyboard('{ArrowDown}');
		const dark = screen.getByRole('radio', { name: 'Dark' });
		await expect.element(dark).toBeChecked();
		await expect.element(dark).toHaveFocus();
		await expect.element(screen.getByText('dark', { exact: true })).toBeVisible();
		expect(onValueChange).toHaveBeenLastCalledWith('dark');
		await screen.getByText('Auto').click();
		await expect.element(screen.getByRole('radio', { name: 'Auto' })).toBeChecked();
		expect(onValueChange).toHaveBeenLastCalledWith('auto');
		await expectNoAxeViolations('component');
	});
});

describe('Switch', () => {
	it('is a named switch with a 44 x 44 target; Space and a click flip aria-checked', async () => {
		const screen = await renderInMain(SwitchHarness, {});
		const toggle = screen.getByRole('switch', { name: 'Reports' });
		await expect.element(toggle).toHaveAttribute('aria-checked', 'false');
		await inBothThemes(() => {
			expectTarget(toggle.element(), 'switch');
		});
		await toggle.click();
		await expect.element(toggle).toHaveAttribute('aria-checked', 'true');
		await expect.element(screen.getByText('On')).toBeVisible();
		await userEvent.keyboard(' ');
		await expect.element(toggle).toHaveAttribute('aria-checked', 'false');
		await expectNoAxeViolations('component');
	});
});

describe('a disabled Checkbox or Switch (KIT-29)', () => {
	it('dims whole, its label with its box, each once', async () => {
		const screen = await renderInMain(DisabledHarness, {});
		/** What the eye sees: the opacity of the element and of everything it stands in. */
		const opacity = (el: Element | null): number =>
			el ? Number(style(el).opacity) * opacity(el.parentElement) : 1;
		for (const name of ['In a row', 'Beside its label', 'Reports', 'In a disabled group']) {
			const text = screen.getByText(name, { exact: true });
			expect(opacity(text.element()), name).toBe(0.5);
			const control = name === 'Reports' ? 'switch' : 'checkbox';
			expect(opacity(screen.getByRole(control, { name }).element()), `${name}, the box`).toBe(0.5);
		}
		expect(opacity(screen.getByText('Not disabled').element())).toBe(1);
	});
});

describe('EmptyState (KIT-18)', () => {
	it('a dashed card with a 17/600 line, a muted line and the action', async () => {
		const screen = await renderInMain(EmptyStateHarness, {});
		const card = document.querySelector('[data-slot="empty-state"]')!;
		expect(style(card).borderStyle).toBe('dashed');
		expect(style(card).borderTopWidth).toBe('1px');
		expect(style(card).borderColor).toBe(token('--border'));
		expect(style(card).backgroundColor).toBe(token('--card'));
		expect(style(card).borderTopLeftRadius).toBe('16px');
		expect(style(card).paddingTop).toBe('22px');
		const title = style(screen.getByText('No reports yet').element());
		expect(title.fontSize).toBe('17px');
		expect(title.fontWeight).toBe('600');
		const line = style(screen.getByText('A report sums up one week.').element());
		expect(line.fontSize).toBe('13.5px');
		expect(line.color).toBe(token('--muted-foreground'));
		await expect.element(screen.getByRole('link', { name: 'Add report' })).toBeVisible();
		await expectNoAxeViolations('component');
	});

	it('breaks a word that is wider than the card, a file name say', async () => {
		await renderInMain(EmptyState, {
			title: 'src/routes/(app)/reports/+page.svelte',
			description: 'src/routes/(app)/reports/archive/+page.svelte',
			class: 'w-40'
		});
		const card = document.querySelector('[data-slot="empty-state"]')!;
		expect(card.scrollWidth).toBe(card.clientWidth);
	});

	it('its title alone is enough', async () => {
		const screen = await renderInMain(EmptyState, { title: 'No reports' });
		await expect.element(screen.getByText('No reports')).toBeVisible();
		expect(document.querySelectorAll('[data-slot="empty-state"] > *')).toHaveLength(1);
	});
});

describe('Tabs', () => {
	it('go on to the next row where they do not fit side by side, whole and in reading order', async () => {
		const screen = await renderInMain(TabsLabelHarness, {});
		const root = document.documentElement;
		const lists = screen.getByRole('tablist').elements();
		const box = (el: Element) => el.getBoundingClientRect();
		try {
			for (const [width, text] of [
				[360, ''],
				[390, '200%'],
				[360, '200%'],
				[320, '200%']
			] as const) {
				await page.viewport(width, 800);
				root.style.fontSize = text;
				for (const list of lists) {
					const tabs = [...list.querySelectorAll<HTMLElement>('[role="tab"]')];
					const place = `${list.getAttribute('aria-label')} at ${width} px ${text}`;
					for (const tab of tabs) {
						const name = `${tab.textContent} of ${place}`;
						expectTarget(tab, name);
						expect(tab.scrollWidth, name).toBeLessThanOrEqual(tab.clientWidth);
						expect(box(tab).right, name).toBeLessThanOrEqual(box(list).right);
						const words = document.createRange();
						words.selectNodeContents(tab);
						const lines = [...words.getClientRects()].length;
						expect(lines, name).toBeLessThanOrEqual(tab.textContent!.split(' ').length);
					}
					if (!text) {
						expect(box(list).height, place).toBe(52);
						expect(new Set(tabs.map((tab) => box(tab).top)).size, place).toBe(1);
						for (const tab of tabs) expect(box(tab).width).toBeCloseTo(box(tabs[0]).width, 1);
					}
					tabs[0].focus();
					for (const [i, tab] of tabs.entries()) {
						await expect.element(page.elementLocator(tab)).toHaveFocus();
						await expect.element(page.elementLocator(tab)).toHaveAttribute('aria-selected', 'true');
						expect(style(tab).backgroundColor, place).toBe(token('--card'));
						const next = tabs[i + 1];
						if (next) {
							const { top, right } = box(tab);
							expect(box(next).top > top || box(next).left >= right, place).toBe(true);
						}
						await userEvent.keyboard('{ArrowRight}');
					}
					await expect.element(page.elementLocator(tabs[0])).toHaveFocus();
				}
				expect(document.scrollingElement!.scrollWidth).toBe(width);
			}
		} finally {
			root.style.fontSize = '';
			await page.viewport(414, 896);
		}
	});

	it('a segmented track of 44 px tabs; arrows select, the selected tab is the card', async () => {
		const screen = await renderInMain(TabsHarness, {});
		const list = screen.getByRole('tablist', { name: 'Measures' });
		expect(style(list.element()).backgroundColor).toBe(token('--muted'));
		expect(style(list.element()).borderTopLeftRadius).toBe('12px');
		const weight = screen.getByRole('tab', { name: 'Weight' });
		await expect.element(weight).toHaveAttribute('aria-selected', 'true');
		await inBothThemes(() => {
			for (const name of ['Weight', 'Length', 'Head']) {
				expectTarget(screen.getByRole('tab', { name }).element(), name);
			}
		});
		expect(style(weight.element()).backgroundColor).toBe(token('--card'));
		expect(style(weight.element()).fontWeight).toBe('600');
		await expect.element(screen.getByRole('tabpanel')).toHaveTextContent('Weight panel');
		(weight.element() as HTMLElement).focus();
		await userEvent.keyboard('{ArrowRight}');
		const length = screen.getByRole('tab', { name: 'Length' });
		await expect.element(length).toHaveAttribute('aria-selected', 'true');
		await expect.element(length).toHaveFocus();
		await expect.element(screen.getByRole('tabpanel')).toHaveTextContent('Length panel');
		await expectNoAxeViolations('component');
	});
});

describe('Toggle and ToggleGroup', () => {
	it('Toggle: a 44 px chip that exposes aria-pressed', async () => {
		const screen = await renderInMain(ToggleHarness, {});
		const bold = screen.getByRole('button', { name: 'Bold' });
		await expect.element(bold).toHaveAttribute('aria-pressed', 'false');
		await inBothThemes(() => {
			expectTarget(bold.element(), 'toggle');
		});
		expect(bold.element().querySelector('svg')).toBeNull();
		await bold.click();
		await expect.element(bold).toHaveAttribute('aria-pressed', 'true');
		await expect.element(screen.getByText('pressed', { exact: true })).toBeVisible();
		expect(style(bold.element()).backgroundColor).toBe(token('--accent'));
		expect(style(bold.element()).borderColor).toBe(token('--primary'));
		// The check of its group sibling: pressed is never colour alone (KIT-29).
		const check = bold.element().querySelector('svg')!;
		expect(check.getAttribute('aria-hidden')).toBe('true');
		expect(style(check).width).toBe('14px');
		await expectNoAxeViolations('component');
	});

	it('ToggleGroup: 44 px chips, radius 8; a pressed chip has aria-pressed and a leading check', async () => {
		const screen = await renderInMain(ToggleGroupHarness, {});
		const chip = (name: string) => screen.getByRole('button', { name });
		const check = (name: string) => chip(name).element().querySelector('svg');
		await expect.element(chip('Read')).toHaveAttribute('aria-pressed', 'true');
		await expect.element(chip('Write')).toHaveAttribute('aria-pressed', 'false');
		expect(check('Read')).not.toBeNull();
		expect(check('Read')!.getAttribute('aria-hidden')).toBe('true');
		expect(check('Write')).toBeNull();
		await inBothThemes(() => {
			for (const name of ['Read', 'Write', 'Admin']) {
				expect(style(chip(name).element()).height, name).toBe('44px');
				expect(style(chip(name).element()).borderTopLeftRadius, name).toBe('8px');
				expectTarget(chip(name).element(), name);
			}
		});
		await chip('Write').click();
		await expect.element(chip('Write')).toHaveAttribute('aria-pressed', 'true');
		expect(check('Write')).not.toBeNull();
		await expect.element(screen.getByText('read,write')).toBeVisible();
		await userEvent.keyboard('{ArrowRight}');
		await expect.element(chip('Admin')).toHaveFocus();
		await userEvent.keyboard(' ');
		await expect.element(chip('Admin')).toHaveAttribute('aria-pressed', 'true');
		await expectNoAxeViolations('component');
	});

	it('toggleVariants and toggleClass give a link the chip, pressed or not (kit v1.4.2)', async () => {
		const screen = await renderInMain(ToggleLinksHarness, {});
		const open = screen.getByRole('link', { name: 'Open' }).element();
		const all = screen.getByRole('link', { name: 'All' }).element();
		const chip = screen.getByText('Chip').element();
		await inBothThemes(() => {
			for (const [el, name] of [
				[open, 'Open'],
				[all, 'All'],
				[chip, 'Chip']
			] as const) {
				expect(style(el).height, name).toBe('44px');
				expect(style(el).borderTopLeftRadius, name).toBe('8px');
			}
			expect(style(open).backgroundColor).toBe(token('--accent'));
			expect(style(open).borderColor).toBe(token('--primary'));
			expect(style(chip).backgroundColor).toBe(token('--accent'));
			expect(style(all).backgroundColor).toBe(token('--card'));
			expect(style(all).borderColor).toBe(token('--border'));
		});
		await expectNoAxeViolations('component');
	});
});

describe('Collapsible', () => {
	it('its words wrap inside it, and its mark stays beside the first line', async () => {
		await renderInMain(CollapsibleLabelHarness, {});
		const root = document.documentElement;
		const middle = ({ top, bottom }: DOMRect) => (top + bottom) / 2;
		const at = (id: string) => {
			const summary = page.getByTestId(id).element().querySelector('summary')!;
			const words = document.createRange();
			words.selectNodeContents(summary.querySelector('span')!);
			const lines = [...words.getClientRects()];
			const mark = summary.querySelector('svg')!.getBoundingClientRect();
			return { summary: summary.getBoundingClientRect(), lines, mark };
		};
		try {
			for (const [width, text] of [
				[360, ''],
				[390, '200%'],
				[360, '200%'],
				[320, '200%']
			] as const) {
				await page.viewport(width, 800);
				root.style.fontSize = text;
				for (const id of ['short', 'sentence', 'too long']) {
					const { summary, lines, mark } = at(id);
					const name = `${id} at ${width} px ${text}`;
					expect(Math.max(...lines.map((r) => r.right)), name).toBeLessThanOrEqual(mark.left);
					expect(Math.abs(middle(mark) - middle(lines[0])), name).toBeLessThanOrEqual(1);
					expect(lines[0].top - summary.top, name).toBeGreaterThanOrEqual(8);
					if (!text) expect(summary.height, name).toBe(52);
					// "Send the", "summary" and "automatically", whole from 360 px.
					if (id === 'sentence' && text && width >= 360) expect(lines, name).toHaveLength(3);
				}
				// A row of a list holds a name and its details: the mark is in the middle of both.
				const { summary, mark } = at('row');
				expect(Math.abs(middle(mark) - middle(summary))).toBeLessThanOrEqual(1);
				expect(document.scrollingElement!.scrollWidth).toBe(width);
			}
		} finally {
			root.style.fontSize = '';
			await page.viewport(414, 896);
		}
	});

	it('is a native disclosure: a summary of at least 44 px that Enter and Space open and close', async () => {
		const screen = await renderInMain(CollapsibleHarness, {});
		const summary = screen.getByText('Details').element().closest('summary')!;
		const details = summary.closest('details')!;
		expect(details.open).toBe(false);
		await inBothThemes(() => {
			expectTarget(summary, 'summary');
		});
		summary.focus();
		await userEvent.keyboard('{Enter}');
		expect(details.open).toBe(true);
		await expect.element(screen.getByText('The hidden part.')).toBeVisible();
		await expect.element(screen.getByText('open', { exact: true })).toBeVisible();
		await userEvent.keyboard(' ');
		expect(details.open).toBe(false);
		await expectNoAxeViolations('component');
	});

	it('the chevron turns only when the user allows motion', async () => {
		await motion('reduce');
		const screen = await renderInMain(CollapsibleHarness, {});
		const chevron = screen.getByText('Details').element().closest('summary')!.querySelector('svg')!;
		expect(style(chevron).transitionDuration).toBe('0s');
		await motion('no-preference');
		expect(style(chevron).transitionDuration).not.toBe('0s');
	});
});

describe('Progress, Separator and Textarea', () => {
	it('Progress is a labelled 8 px progressbar, indeterminate without a value', async () => {
		const screen = await renderInMain(ProgressHarness, {});
		const upload = screen.getByRole('progressbar', { name: 'Upload' });
		expect((upload.element() as HTMLProgressElement).value).toBe(30);
		expect(style(upload.element()).height).toBe('8px');
		const waiting = screen.getByRole('progressbar', { name: 'Waiting' }).element();
		expect(waiting.hasAttribute('value')).toBe(false);
		// The bar is --primary unless --progress-indicator names another colour (kit v1.4.2). A progress bar's pseudo
		// element has no computed style to read, so its pixels are compared with a swatch of each token.
		const pixel = async (el: Element, x: number): Promise<number[]> => {
			const base64 = await page.screenshot({ element: el, save: false });
			const png = Uint8Array.from(atob(base64), (c) => c.charCodeAt(0));
			const image = await createImageBitmap(new Blob([png], { type: 'image/png' }));
			const canvas = new OffscreenCanvas(image.width, image.height);
			const context = canvas.getContext('2d')!;
			context.drawImage(image, 0, 0);
			return [
				...context.getImageData(Math.floor(image.width * x), Math.floor(image.height / 2), 1, 1)
					.data
			].slice(0, 3);
		};
		const near = (a: number[], b: number[]) => a.every((v, i) => Math.abs(v - b[i]) <= 2);
		await inBothThemes(async () => {
			const primary = await pixel(screen.getByTestId('swatch-primary').element(), 0.5);
			const destructive = await pixel(screen.getByTestId('swatch-destructive').element(), 0.5);
			const upload = await pixel(
				screen.getByRole('progressbar', { name: 'Upload' }).element(),
				0.1
			);
			const goal = await pixel(screen.getByRole('progressbar', { name: 'Goal' }).element(), 0.3);
			expect(near(upload, primary), `Upload ${upload}, primary ${primary}`).toBe(true);
			expect(near(goal, destructive), `Goal ${goal}, destructive ${destructive}`).toBe(true);
		});
		await expectNoAxeViolations('component');
	});

	it('Separator is a 1 px border-coloured rule, horizontal or vertical', async () => {
		const screen = await renderInMain(SeparatorHarness, {});
		const [horizontal, vertical] = screen.container.querySelectorAll('[data-slot="separator"]');
		expect(style(horizontal).height).toBe('1px');
		expect(style(horizontal).backgroundColor).toBe(token('--border'));
		expect(style(vertical).width).toBe('1px');
		await expectNoAxeViolations('component');
	});

	it('Textarea: at least 96 px, 16 px text, radius 8; binds; focus and invalid as an input', async () => {
		const screen = await renderInMain(TextareaHarness, {});
		const textarea = screen.getByLabelText('Notes');
		const el = textarea.element() as HTMLTextAreaElement;
		expect(el.tagName).toBe('TEXTAREA');
		expect(parseFloat(style(el).height)).toBeGreaterThanOrEqual(96);
		expect(style(el).fontSize).toBe('16px');
		expect(style(el).borderTopLeftRadius).toBe('8px');
		expect(style(el).resize).toBe('vertical');
		await textarea.fill('second');
		await expect.element(screen.getByText('second')).toBeVisible();
		el.focus({ focusVisible: true } as FocusOptions);
		expect(style(el).borderColor).toBe(token('--primary'));
		expect(style(el).outlineStyle).toBe('none');
		await expectNoAxeViolations('component');
		el.blur();
		await screen.rerender({ invalid: true });
		expect(style(el).borderColor).toBe(token('--destructive'));
	});
});
