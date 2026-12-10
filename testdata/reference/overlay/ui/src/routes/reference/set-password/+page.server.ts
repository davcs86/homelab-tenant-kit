import { fail } from '@sveltejs/kit';
import { passwordProblem } from '@hom3lab/tenant-kit-ui';
import type { Actions, PageServerLoad } from './$types';

// The signed-in account's username: the palette proof's layout shows it, read-only, as its product's page does.
export const load: PageServerLoad = async ({ locals }) => {
	const user = await locals.user;
	return { username: user?.username ?? '' };
};

// A page outside the shell (DESIGN §3.4) that keeps nothing: a password the form refuses is refused here in the
// same sentences, and any other is answered "set" without being stored.
export const actions: Actions = {
	default: async ({ request }) => {
		const form = await request.formData();
		const value = (name: string) => {
			const v = form.get(name);
			return typeof v === 'string' ? v : '';
		};
		const problem = passwordProblem(value('password'), value('confirm'));
		if (problem) return fail(400, { message: problem.message });
		return { set: true };
	}
};
