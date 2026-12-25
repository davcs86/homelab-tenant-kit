import { admin, dialog, hydrated, signIn, test } from './reference';

// The offline components from fixed props (VERIFICATION §2 item 7): every word of SyncStatus, then SyncSheet with a
// waiting entry, a group row, a refused and a stuck entry, something of the app's own, "Update ready" and the
// unpersisted-storage note, then its Discard confirmation.
test('sync', async ({ page, capture }) => {
	await signIn(page, admin);
	await hydrated(page, '/reference/sync?section=statuses');
	await capture('01-statuses');

	await hydrated(page, '/reference/sync?section=sheet');
	const sheet = await dialog(
		page,
		() => page.getByRole('button', { name: 'Open the sync sheet', exact: true }),
		'Sync'
	);
	await sheet.getByText('Rename record').waitFor();
	await capture('02-sheet');

	await dialog(
		page,
		() => sheet.getByRole('button', { name: 'Discard', exact: true }).first(),
		'Discard Rename record?',
		'alertdialog'
	);
	await capture('03-discard-confirm');
});
