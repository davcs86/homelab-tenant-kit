import { admin, dialog, expect, hydrated, records, signIn, test } from './reference';

// The tenant's own record list: empty, filled, Add item and Edit item in their sheets, and a save that fails in
// the sheet (the store fails the next save on request), which keeps the sheet and every value.
test('records', async ({ page, capture }) => {
	await signIn(page, admin);
	await hydrated(page, '/reference/records');
	await records(page, 'empty');
	await hydrated(page, '/reference/records');
	await expect(page.getByText('No items yet')).toBeVisible();
	await capture('01-empty');

	await records(page, 'seeded');
	await hydrated(page, '/reference/records');
	await expect(page.getByRole('list', { name: 'Items' }).getByText('Stock count', { exact: true })).toBeVisible();
	await capture('02-filled');

	await dialog(page, () => page.getByRole('link', { name: 'Add item', exact: true }), 'Add item');
	await capture('03-add-sheet');

	await hydrated(page, '/reference/records');
	const edit = await dialog(
		page,
		() => page.getByRole('link', { name: 'Edit Stock count', exact: true }),
		'Edit Stock count'
	);
	await expect(edit.getByLabel('Name')).toHaveValue('Stock count');
	await capture('04-edit-sheet');

	await records(page, 'fail-next');
	await edit.getByLabel('Note').fill('Both stores, and the warehouse.');
	await edit.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(edit.getByText('Couldn’t save.')).toBeVisible();
	await expect(edit.getByLabel('Note')).toHaveValue('Both stores, and the warehouse.');
	await capture('05-failed-save');
});
