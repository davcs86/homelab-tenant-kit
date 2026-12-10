import { admin, dialog, hydrated, isPhone, signIn, test } from './reference';

// The More sheet of the phone's tab bar; wider, the side navigation shows its entries and there is no More.
test('more', async ({ page, capture }) => {
	test.skip(!isPhone(page), 'the More sheet is the phone layout only (390 px)');
	await signIn(page, admin);
	await hydrated(page, '/');
	await dialog(page, () => page.getByRole('button', { name: 'More', exact: true }), 'More');
	await capture('01-sheet');
});
