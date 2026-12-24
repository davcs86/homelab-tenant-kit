/** The hidden field with which a form asks for a key (the add-screen skill). */
const FIELD = 'idempotency-key';

/** The key each form sends until its save is stored, and the page's own at the time, which the form carried. */
const keys = new WeakMap<HTMLFormElement, { key: string; given: FormDataEntryValue }>();

const newKey = () =>
	Array.from(
		// Not randomUUID, which only a secure context has.
		crypto.getRandomValues(new Uint8Array(16)),
		(byte) => byte.toString(16).padStart(2, '0')
	).join('');

/**
 * Puts the form's own key in the place of the page's, which can be an earlier entry's: SvelteKit keeps a page's data
 * for the next sheet and for Forward. A button that adds something at once also gets a new one when the page's
 * changes: the page has loaded again and shows what is stored, so the next press is meant.
 */
export function giveKey(form: HTMLFormElement, data: FormData): void {
	const given = data.get(FIELD);
	if (given === null) return;
	const filledIn = form.querySelector('input:not([type=hidden]), select, textarea') !== null;
	let mine = keys.get(form);
	if (!mine || (!filledIn && mine.given !== given)) {
		mine = { key: newKey(), given };
		keys.set(form, mine);
	}
	data.set(FIELD, mine.key);
}

/** The save is stored: the next one from this form is another entry. */
export const keySpent = (form: HTMLFormElement) => keys.delete(form);
