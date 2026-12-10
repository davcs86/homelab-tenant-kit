import { error, fail, redirect } from '@sveltejs/kit';
import { KINDS, add, failing, read } from '../store.server.js';
import type { Actions, PageServerLoad } from './$types';

export const load: PageServerLoad = () => ({ kinds: [...KINDS] });

export const actions: Actions = {
	default: async ({ request }) => {
		const { item, errors } = read(await request.formData());
		if (Object.keys(errors).length > 0) return fail(400, { item, errors });
		if (failing()) error(503, 'This save fails on purpose');
		add(item);
		redirect(303, '/reference/records');
	}
};
