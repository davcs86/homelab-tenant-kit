import { tick } from 'svelte';
import { page } from '$app/state';

type Field = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;
/** What the person last put into a field: when (by `clock`), on which page, and where the cursor stood. */
type Typed = { at: number; path: string; value: string | boolean; cursor: [number, number] | null };

let clock = 0;
const typed = new WeakMap<Field, Typed>();
/** Up to when what was typed into a form is stored. */
const stored = new WeakMap<HTMLFormElement, number>();
/** The forms of `once`, which knows from the answer whether they are stored; any other counts as stored when sent. */
const guarded = new WeakSet<HTMLFormElement>();
/** The password and file fields that the person has filled in: what is in them is not kept here. */
const secret = new WeakSet<Element>();
/** While a field is told what is back in it. */
let puttingBack = false;

const isField = (target: unknown): target is Field =>
	(target instanceof HTMLInputElement && !['file', 'password'].includes(target.type)) ||
	target instanceof HTMLTextAreaElement ||
	(target instanceof HTMLSelectElement && !target.multiple);
const isTicked = (field: Field): field is HTMLInputElement =>
	field instanceof HTMLInputElement && (field.type === 'checkbox' || field.type === 'radio');
const valueOf = (field: Field) => (isTicked(field) ? field.checked : field.value);

function cursorOf(field: Field): Typed['cursor'] {
	if (isTicked(field) || field instanceof HTMLSelectElement) return null;
	const { selectionStart, selectionEnd } = field;
	return selectionStart === null || selectionEnd === null ? null : [selectionStart, selectionEnd];
}

if (typeof document !== 'undefined') {
	const note = (event: Event) => {
		const { target } = event;
		// A browser that fills in a saved password names no inputType.
		if (
			target instanceof HTMLInputElement &&
			(target.type === 'file' || (event as InputEvent).inputType)
		)
			secret.add(target);
		if (!isField(target)) return;
		const path = page.url.pathname;
		typed.set(target, { at: ++clock, path, value: valueOf(target), cursor: cursorOf(target) });
	};
	document.addEventListener('input', note, true);
	document.addEventListener('submit', ({ target }) => {
		if (target instanceof HTMLFormElement && !guarded.has(target)) stored.set(target, clock);
	});
	// A form that sends itself on a change: putting a field back is not the person's change.
	const notSent = (event: Event) => {
		if (!puttingBack) return;
		event.preventDefault();
		event.stopImmediatePropagation();
	};
	document.addEventListener('submit', notSent, true);
}

/** Marks a form as sent by `once`: the returned `since` divides what was sent from what is typed after it. */
export function sending(form: HTMLFormElement): number {
	guarded.add(form);
	return clock;
}

export function isStored(form: HTMLFormElement, since: number): void {
	stored.set(form, since);
}

/**
 * Whether a form of the page holds what the person typed and nothing has stored, which a reload would lose. Only `once`
 * knows that what it sent is stored: another form that was sent holds it until the page takes it out of the fields.
 */
export function holdsTyped(): boolean {
	const path = page.url.pathname;
	const unstored = (form: HTMLFormElement, field: Element) => {
		if (!isField(field)) return secret.has(field) && (field as HTMLInputElement).value !== '';
		const was = typed.get(field);
		if (!was || was.path !== path || was.value !== valueOf(field)) return false;
		return !guarded.has(form) || was.at > (stored.get(form) ?? 0);
	};
	return [...document.forms].some((form) => [...form.elements].some((f) => unstored(form, f)));
}

/**
 * Makes a change that writes to the page's fields (an answer, a load, a reset), and puts back what the person has typed
 * and not saved, also what is typed while it runs. Of `form` only what was typed after `since`: the rest was sent, and
 * the answer may word it anew.
 */
export async function keepTyped(
	change: () => unknown,
	form?: HTMLFormElement,
	since = 0
): Promise<void> {
	const path = page.url.pathname;
	const fields = () => [...document.forms].flatMap((f) => [...f.elements]).filter(isField);
	// A field that the page itself has changed since does not hold what the person typed.
	for (const field of fields()) if (typed.get(field)?.value !== valueOf(field)) typed.delete(field);
	await change();
	await tick();
	if (page.url.pathname !== path) return;
	const kept: [Field, Typed][] = [];
	for (const field of fields()) {
		const was = typed.get(field);
		if (!was || was.path !== path) continue;
		if (was.at <= Math.max(stored.get(field.form!) ?? 0, field.form === form ? since : 0)) continue;
		kept.push([field, was]);
	}
	// In the order of the person, each let through before the next: a choice may fill the fields after it.
	for (const [field, was] of kept.sort(([, a], [, b]) => a.at - b.at)) {
		if (was.value === valueOf(field)) continue;
		putBack(field, was);
		await tick();
	}
}

function putBack(field: Field, { value, cursor }: Typed): void {
	if (isTicked(field)) field.checked = value as boolean;
	else field.value = value as string;
	if (cursor && field === document.activeElement)
		(field as HTMLInputElement).setSelectionRange(...cursor);
	// Bubbling, as the person's own does: Svelte hears a field's onchange and oninput at the root.
	const event = isTicked(field) || field instanceof HTMLSelectElement ? 'change' : 'input';
	puttingBack = true;
	field.dispatchEvent(new Event(event, { bubbles: true }));
	puttingBack = false;
}
