import { error, fail, redirect } from '@sveltejs/kit';
import { KINDS, failing, find, read, update } from '../../store.server.js';
import type { Actions, PageServerLoad } from './$types';

export const load: PageServerLoad = ({ params }) => {
	const item = find(params.id);
	if (!item) error(404, 'Not Found');
	return { item, kinds: [...KINDS] };
};

export const actions: Actions = {
	default: async ({ params, request }) => {
		const { item, errors } = read(await request.formData());
		if (Object.keys(errors).length > 0) return fail(400, { item, errors });
		if (failing()) error(503, 'This save fails on purpose');
		if (!update({ ...item, id: params.id })) error(404, 'Not Found');
		redirect(303, '/reference/records');
	}
};
