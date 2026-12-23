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
					.getByRole('rowheader', { name: role, exact: true })
					.element()
					.closest('tr')!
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
		expect(screen.getByRole('table').element().closest('[data-slot="page-main"]')).not.toBeNull();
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
		expect(summaries.map((s) => s.textContent?.trim())).toEqual(['2 permissions', '1 permission']);
		expect(summaries[0].getBoundingClientRect().height).toBeGreaterThanOrEqual(44);
		await expect.element(screen.getByText('report:write')).toBeVisible();
		summaries[0].click();
		await expect.element(screen.getByText('report:write')).not.toBeVisible();
		expect(details[0].open).toBe(false);
		await expectNoAxeViolations();
	});
});
