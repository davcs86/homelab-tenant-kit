import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { page, userEvent } from 'vitest/browser';
import { expectNoAxeViolations } from './axe.js';
import BadgeToneHarness from './fixtures/BadgeToneHarness.svelte';
import LoginOptionsHarness from './fixtures/LoginOptionsHarness.svelte';
import MenuDrawerHarness from './fixtures/MenuDrawerHarness.svelte';
import MenuHarness from './fixtures/MenuHarness.svelte';
import MenuLongHarness from './fixtures/MenuLongHarness.svelte';
import { render } from 'vitest-browser-svelte';
import { kit } from './app/kit.svelte.js';
import { closeAnyDrawer, renderInMain } from './render.js';

const token = (name: string) => {
	const probe = document.body.appendChild(document.createElement('span'));
	probe.style.color = `var(${name})`;
	const colour = getComputedStyle(probe).color;
	probe.remove();
	return colour;
};

describe('Menu (v1.8, COMPONENTS §20)', () => {
	it('the trigger is a 48 px icon button named and titled by its label; the menu is closed at first', async () => {
		const screen = await renderInMain(MenuHarness, { onSelect: () => {} });
		const trigger = screen.getByRole('button', { name: 'Actions for order 7' });
		await expect.element(trigger).toHaveAttribute('title', 'Actions for order 7');
		const box = trigger.element().getBoundingClientRect();
		expect([box.width, box.height]).toEqual([48, 48]);
		await expect.element(page.getByRole('menu')).not.toBeInTheDocument();
		await expectNoAxeViolations('component');
	});

	it('opens on a click: rows of 44 px on the popover surface; choosing an action calls it, closes the menu and gives focus back to the trigger', async () => {
		const onSelect = vi.fn();
		const screen = await renderInMain(MenuHarness, { onSelect });
		const trigger = screen.getByRole('button', { name: 'Actions for order 7' });
		await trigger.click();
		const menu = page.getByRole('menu');
		await expect.element(menu).toBeVisible();
		expect(getComputedStyle(menu.element()).backgroundColor).toBe(tokenBg('--popover'));
		for (const row of menu.element().querySelectorAll('[role^=menuitem]')) {
			expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
		}
		expect(
			getComputedStyle(menu.getByRole('menuitem', { name: 'Cancel order' }).element()).color
		).toBe(token('--destructive'));
		await expectNoAxeViolations('component');
		await menu.getByRole('menuitem', { name: 'Edit' }).click();
		expect(onSelect).toHaveBeenCalledExactlyOnceWith('edit');
		await expect.element(page.getByRole('menu')).not.toBeInTheDocument();
		await vi.waitFor(() => expect(document.activeElement).toBe(trigger.element()));
		// Nothing is left over the page: the next click lands.
		await screen.getByRole('button', { name: 'After' }).click();
		expect(document.activeElement).toBe(screen.getByRole('button', { name: 'After' }).element());
	});

	it('works from the keyboard: Enter opens it, End goes to the last action, Enter chooses it, Escape closes it', async () => {
		const onSelect = vi.fn();
		const screen = await renderInMain(MenuHarness, { onSelect });
		const trigger = screen.getByRole('button', { name: 'Actions for order 7' }).element();
		trigger.focus();
		await userEvent.keyboard('{Enter}');
		await expect.element(page.getByRole('menu')).toBeVisible();
		await userEvent.keyboard('{End}');
		await vi.waitFor(() =>
			expect(document.activeElement?.textContent?.trim()).toBe('Cancel order')
		);
		await userEvent.keyboard('{Enter}');
		expect(onSelect).toHaveBeenCalledExactlyOnceWith('cancel');
		await vi.waitFor(() => expect(document.activeElement).toBe(trigger));
		await userEvent.keyboard('{Enter}');
		await expect.element(page.getByRole('menu')).toBeVisible();
		await userEvent.keyboard('{Escape}');
		await expect.element(page.getByRole('menu')).not.toBeInTheDocument();
		await vi.waitFor(() => expect(document.activeElement).toBe(trigger));
	});

	it('a choice that is on or off shows a check when on, and ticking it keeps the menu open', async () => {
		const screen = await renderInMain(MenuHarness, { onSelect: () => {} });
		await screen.getByRole('button', { name: 'Actions for order 7' }).click();
		const choice = page.getByRole('menuitemcheckbox', { name: 'Only mine' });
		await expect.element(choice).toHaveAttribute('aria-checked', 'false');
		expect(choice.element().querySelector('svg')).toBeNull();
		await choice.click();
		await expect.element(choice).toHaveAttribute('aria-checked', 'true');
		expect(choice.element().querySelector('svg')).not.toBeNull();
		await expect.element(page.getByRole('menu')).toBeVisible();
		await userEvent.keyboard('{Escape}');
	});
});

describe('Menu on a small window and in a page (v1.9)', () => {
	afterEach(async () => {
		document.documentElement.style.removeProperty('font-size');
		await page.viewport(414, 896);
	});

	it('at 360 px and 200 % text it stays in the window, and long words wrap in rows of 44 px or more', async () => {
		await page.viewport(360, 780);
		document.documentElement.style.fontSize = '200%';
		for (const inSheet of [false, true]) {
			const screen = await renderInMain(MenuLongHarness, { inSheet });
			if (inSheet) await screen.getByRole('button', { name: 'Open the sheet' }).click();
			const trigger = page.getByRole('button', { name: /^Actions for/ });
			await trigger.click();
			const menu = page.getByRole('menu', { name: /^Actions for/ });
			await expect.element(menu).toBeVisible();
			const rows = [...menu.element().querySelectorAll('[role^=menuitem]')];
			// The row itself is on top, not cut off by what the menu opened in.
			const onTop = (row: Element) => {
				const { left, right, top } = row.getBoundingClientRect();
				return row.contains(document.elementFromPoint((left + right) / 2, top + 22));
			};
			// Within its first frame the menu is off the window, then in its place under the sheet's overlay.
			await vi.waitFor(() => expect(onTop(rows[0]!)).toBe(true));
			const box = menu.element().getBoundingClientRect();
			expect(box.left).toBeGreaterThanOrEqual(0);
			expect(box.right).toBeLessThanOrEqual(360);
			expect(box.top).toBeGreaterThanOrEqual(0);
			expect(box.bottom).toBeLessThanOrEqual(780);
			expect(menu.element().scrollWidth).toBe(menu.element().clientWidth);
			for (const row of rows) {
				expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
				expect(row.scrollWidth, row.textContent!).toBeLessThanOrEqual(row.clientWidth);
				// The list scrolls to its last rows.
				row.scrollIntoView({ block: 'nearest' });
				expect(onTop(row), row.textContent!).toBe(true);
			}
			expect(document.documentElement.scrollWidth).toBe(360);
			await userEvent.keyboard('{Escape}');
			await expect.element(menu).not.toBeInTheDocument();
			await screen.unmount();
		}
	});

	it('an open menu keeps the name that the app gives it', async () => {
		const screen = await renderInMain(MenuLongHarness, { name: 'Orders' });
		await screen.getByRole('button', { name: /^Actions for/ }).click();
		await expect.element(page.getByRole('menu', { name: 'Orders' })).toBeVisible();
		await userEvent.keyboard('{Escape}');
	});

	it('an open menu is in the main landmark of its page', async () => {
		await page.viewport(1280, 800);
		const screen = await render(MenuDrawerHarness);
		await screen.getByRole('button', { name: 'Actions for users' }).click();
		await expect.element(page.getByRole('menu')).toBeVisible();
		await expectNoAxeViolations('page');
		await userEvent.keyboard('{Escape}');
	});
});

describe('openDrawer (v1.8): a sheet from an action of a menu', () => {
	beforeEach(() => kit.reset());
	afterEach(async () => {
		await closeAnyDrawer();
		await page.viewport(414, 896);
	});

	it('opens the page in a sheet as its link would, and closing gives focus back to the menu trigger', async () => {
		await page.viewport(1280, 800);
		const screen = await render(MenuDrawerHarness);
		const trigger = screen.getByRole('button', { name: 'Actions for users' });
		await trigger.click();
		await page.getByRole('menuitem', { name: 'Add user' }).click();
		const sheet = page.getByRole('dialog', { name: 'Add user' });
		await expect.element(sheet).toBeVisible();
		await expect.element(page.getByRole('menu')).not.toBeInTheDocument();
		expect(kit.preloads).toEqual(['/users/new']);
		await userEvent.keyboard('{Escape}');
		await expect.element(sheet).not.toBeInTheDocument();
		await vi.waitFor(() => expect(document.activeElement).toBe(trigger.element()));
	});

	it('a page that is not one of the host routes is visited instead', async () => {
		await page.viewport(1280, 800);
		const screen = await render(MenuDrawerHarness);
		await screen.getByRole('button', { name: 'Actions for users' }).click();
		await page.getByRole('menuitem', { name: 'Elsewhere' }).click();
		await vi.waitFor(() => expect(kit.gotos.at(-1)).toBe('/elsewhere'));
		await expect.element(page.getByRole('dialog')).not.toBeInTheDocument();
	});
});

function tokenBg(name: string): string {
	const probe = document.body.appendChild(document.createElement('span'));
	probe.style.backgroundColor = `var(${name})`;
	const colour = getComputedStyle(probe).backgroundColor;
	probe.remove();
	return colour;
}

describe('Badge tone (v1.8, COMPONENTS §6)', () => {
	it('a class that sets --badge-tone gives the text and the border that token; without one it is as before', async () => {
		const screen = await renderInMain(BadgeToneHarness, {});
		const plain = getComputedStyle(screen.getByText('Plain').element());
		expect(plain.color).toBe(token('--muted-foreground'));
		expect(plain.borderTopColor).toBe(token('--border'));
		const toned = getComputedStyle(screen.getByText('Sell').element());
		expect(toned.color).toBe(token('--destructive'));
		expect(toned.borderTopColor).toBe(token('--destructive'));
		expect(toned.backgroundColor).toBe(plain.backgroundColor);
		expect(toned.height).toBe('24px');
		await expectNoAxeViolations('component');
	});
});

describe("LoginScreen's options (v1.8)", () => {
	it('each form has its own: between the password and Sign in, and over the single sign-on button', async () => {
		const screen = await render(LoginOptionsHarness, { onSubmit: () => {} });
		// The first field takes the app's word for it, and still posts as the username.
		const first = screen.getByLabelText('Email');
		await expect.element(first).toHaveAttribute('name', 'username');
		await expect.element(screen.getByLabelText('Username')).not.toBeInTheDocument();
		await screen.getByRole('button', { name: 'Sign in', exact: true }).click();
		await expect.element(first).toHaveAccessibleDescription('Enter your email');
		const box = screen.getByRole('checkbox', { name: 'Remember me' });
		await expect.element(box).toBeVisible();
		const form = box.element().closest('form')!;
		expect(form.contains(screen.getByLabelText('Password').element())).toBe(true);
		const top = (el: Element) => el.getBoundingClientRect().top;
		expect(top(box.element())).toBeGreaterThan(top(screen.getByLabelText('Password').element()));
		expect(top(box.element())).toBeLessThan(
			top(screen.getByRole('button', { name: 'Sign in', exact: true }).element())
		);
		await box.click();
		expect(new FormData(form).get('remember')).toBe('on');

		// The single sign-on form has its own, over its button, and posts them to ssoAction.
		const keep = screen.getByRole('checkbox', { name: 'Keep me signed in for 14 days' });
		const ssoForm = keep.element().closest('form')!;
		expect(ssoForm).not.toBe(form);
		expect(ssoForm.getAttribute('action')).toBe('/sso/start');
		expect(top(keep.element())).toBeLessThan(
			top(screen.getByRole('button', { name: 'Sign in with single sign-on' }).element())
		);
		await keep.click();
		expect(new FormData(ssoForm).get('keep')).toBe('on');
		expect(new FormData(form).get('keep')).toBeNull();
		await expectNoAxeViolations();
	});
});
