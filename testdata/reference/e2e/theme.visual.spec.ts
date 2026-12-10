import { admin, dialog, hydrated, isPhone, signIn, test } from './reference';

// The Change theme sheet over the home page: from More on a phone, from the side navigation wider.
test('theme', async ({ page, capture }) => {
	await signIn(page, admin);
	await hydrated(page, '/');
	const from = isPhone(page)
		? await dialog(page, () => page.getByRole('button', { name: 'More', exact: true }), 'More')
		: page.getByRole('navigation', { name: 'Primary' }).filter({ visible: true });
	await dialog(page, () => from.getByRole('button', { name: 'Change theme' }), 'Change theme');
	await capture('01-sheet');
});
