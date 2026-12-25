import { describe, expect, it } from 'vitest';
import RolesScreen from '../src/lib/screens/RolesScreen.svelte';
import { expectNoAxeViolations } from './axe.js';
import { renderInMain } from './render.js';

describe('RolesScreen', () => {
	it('lists each role with its permissions, read-only, and passes axe', async () => {
		const screen = await renderInMain(RolesScreen, {
			roles: [
				{ name: 'admin', permissions: ['report:read', 'report:write'] },
				{ name: 'viewer', permissions: ['report:read'] }
			]
		});
		await expect.element(screen.getByRole('heading', { level: 1, name: 'Roles' })).toBeVisible();
		const permissions = (role: string) =>
			[
				...screen
					.getByText(role, { exact: true })
					.element()
					.closest('details')!
					.querySelectorAll('li')
			].map((el) => el.textContent?.trim());
		expect(permissions('admin')).toEqual(['report:read', 'report:write']);
		expect(permissions('viewer')).toEqual(['report:read']);
		expect(screen.getByRole('button').elements()).toHaveLength(0);
		expect(screen.getByRole('textbox').elements()).toHaveLength(0);
		await expectNoAxeViolations();
	});

	it('says where roles come from, in the right column (KIT-06, KIT-46)', async () => {
		const screen = await renderInMain(RolesScreen, { roles: [{ name: 'admin', permissions: [] }] });
		const note = screen.getByText('Roles come with the app and cannot be changed here.');
		await expect.element(note).toBeVisible();
		expect(note.element().closest('[data-slot="page-aside"]')).not.toBeNull();
		expect(
			screen.getByRole('list', { name: 'Roles' }).element().closest('[data-slot="page-main"]')
		).not.toBeNull();
	});

	it('a role that says what it allows shows it under its name, another shows nothing (KIT-32)', async () => {
		const screen = await renderInMain(RolesScreen, {
			roles: [
				{ name: 'admin', permissions: ['report:read'], description: 'Manages people' },
				{ name: 'editor', permissions: ['report:read'], description: '' },
				{ name: 'viewer', permissions: ['report:read'] }
			]
		});
		const words = screen.getByText('Manages people', { exact: true });
		await expect.element(words).toBeVisible();
		const name = screen.getByText('admin', { exact: true }).element().getBoundingClientRect();
		const count = screen.getByText('1 permission').first().element();
		const box = words.element().getBoundingClientRect();
		expect(box.top).toBeGreaterThanOrEqual(name.bottom);
		// The count keeps its line, under the words.
		const range = document.createRange();
		range.selectNodeContents(count.lastChild!);
		expect(range.getBoundingClientRect().top).toBeGreaterThanOrEqual(box.bottom - 1);
		expect(
			[...document.querySelectorAll('summary')].map((s) =>
				s.textContent?.replace(/\s+/g, ' ').trim()
			)
		).toEqual(['admin Manages people 1 permission', 'editor 1 permission', 'viewer 1 permission']);
		await expectNoAxeViolations();
	});

	it('says so when there are no roles, in an empty state', async () => {
		const screen = await renderInMain(RolesScreen, { roles: [] });
		await expect.element(screen.getByText('No roles are defined')).toBeVisible();
		expect(document.querySelector('[data-slot="empty-state"]')).not.toBeNull();
		await expectNoAxeViolations();
	});
});

describe('RolesScreen collapsibles', () => {
	it('each role is a collapsible of its permissions, open at first, that folds without JavaScript', async () => {
		const screen = await renderInMain(RolesScreen, {
			roles: [
				{ name: 'admin', permissions: ['report:read', 'report:write'] },
				{ name: 'viewer', permissions: ['report:read'] }
			]
		});
		const details = [...document.querySelectorAll('details')];
		expect(details).toHaveLength(2);
		expect(details.every((d) => d.open)).toBe(true);
		const summaries = details.map((d) => d.querySelector('summary')!);
		// One card with a row per role: its name, then the count (KIT-19).
		expect(summaries.map((s) => s.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
			'admin 2 permissions',
			'viewer 1 permission'
		]);
		const list = screen.getByRole('list', { name: 'Roles' }).element();
		expect(details.every((d) => d.parentElement!.parentElement === list)).toBe(true);
		expect(details.map((d) => getComputedStyle(d).borderWidth)).toEqual(['0px', '0px']);
		expect(summaries[0].getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
		await expect.element(screen.getByText('report:write')).toBeVisible();
		summaries[0].click();
		await expect.element(screen.getByText('report:write')).not.toBeVisible();
		expect(details[0].open).toBe(false);
		await expectNoAxeViolations();
	});
});
