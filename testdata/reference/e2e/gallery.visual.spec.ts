import { admin, dialog, expect, hydrated, signIn, test } from './reference';

// The component gallery, a section (or a group of small ones) per state, then a dialog and two toasts over it. The
// gallery's alert dialog and sheet are not captured here: the kit's states show them (tokens/04-revoke-confirm,
// theme/01-sheet, users/02-add-user-sheet, records/03-add-sheet).
const SECTIONS = [
	'buttons',
	'badges-and-alerts',
	'cards',
	'fields',
	'choices',
	'disclosure-and-progress',
	'table-and-headers',
	'error-summary'
];
const state = (n: number, name: string) => `${String(n).padStart(2, '0')}-${name}`;

test('gallery', async ({ page, capture }) => {
	await signIn(page, admin);
	let n = 0;
	for (const section of SECTIONS) {
		await hydrated(page, `/reference/gallery?section=${section}`);
		// A focused field shows its focus ring.
		if (section === 'fields') await page.getByLabel('Focused').focus();
		await capture(state(++n, section));
	}

	const overlays = () => hydrated(page, '/reference/gallery?section=overlays');
	await overlays();
	await dialog(page, () => page.getByRole('button', { name: 'Open a dialog' }), 'Item details');
	await capture(state(++n, 'dialog'));

	await overlays();
	await page.getByRole('button', { name: 'Show a toast with Undo', exact: true }).click();
	await expect(page.getByRole('button', { name: 'Undo', exact: true })).toBeVisible();
	await capture(state(++n, 'toast'));

	await overlays();
	await page.getByRole('button', { name: 'Show a failure toast', exact: true }).click();
	await expect(page.getByText("No connection, so this wasn't saved.")).toBeVisible();
	await capture(state(++n, 'failure-toast'));
});
