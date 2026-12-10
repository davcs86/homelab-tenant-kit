import { fail } from '@sveltejs/kit';
import { passwordProblem } from '@hom3lab/tenant-kit-ui';
import type { Actions } from './$types';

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
