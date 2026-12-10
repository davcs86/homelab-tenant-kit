import { fail } from '@sveltejs/kit';
import type { Actions } from './$types';

// The kit's sign-in screen drawn from props on a page of the tenant's own (/login is the kit's): it signs no one in.
export const actions: Actions = {
	default: async ({ request }) => {
		const form = await request.formData();
		const username = form.get('username');
		return fail(400, {
			username: typeof username === 'string' ? username : '',
			error: 'This page shows the sign-in screen only; sign in at /login.'
		});
	}
};
