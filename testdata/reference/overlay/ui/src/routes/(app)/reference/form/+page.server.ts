import { fail } from '@sveltejs/kit';
import type { Actions } from './$types';

const text = (form: FormData, name: string) => {
	const v = form.get(name);
	return typeof v === 'string' ? v.trim() : '';
};

// The wide form keeps nothing: a complete form is answered "saved", an incomplete one names each missing field.
export const actions: Actions = {
	default: async ({ request }) => {
		const form = await request.formData();
		const values = {
			title: text(form, 'title'),
			starts: text(form, 'starts'),
			place: text(form, 'place'),
			notes: text(form, 'notes')
		};
		const errors: Record<string, string> = {};
		if (!values.title) errors.title = 'Enter a title';
		if (!/^\d{4}-\d{2}-\d{2}$/.test(values.starts)) errors.starts = 'Enter a date as YYYY-MM-DD';
		if (Object.keys(errors).length > 0) return fail(400, { values, errors });
		return { values, saved: true };
	}
};
