import type { ActionResult } from '$app/forms';
import { toast } from '../components/toaster/toast.js';
import { SENTENCES } from '../sentences.js';

/** What an alert or a toast says of a save that failed, and the step it offers, if there is one. */
type Told = { title: string; sentence: string; offer?: 'sign-in' | 'reload' };

/** A save that failed, in the fixed words of DESIGN §8.2: which outcome it is, and what to tell the person. */
export type SaveFailure = Told & {
	outcome: 'offline' | 'server-error' | 'signed-out' | 'someone-else';
};

const title = "Couldn't save.";
const OFFLINE: SaveFailure = {
	outcome: 'offline',
	title,
	sentence: SENTENCES.notSavedOffline
};
const SERVER_ERROR: SaveFailure = {
	outcome: 'server-error',
	title,
	sentence: SENTENCES.notSavedServerError
};
const SIGNED_OUT: SaveFailure = {
	outcome: 'signed-out',
	title,
	sentence: SENTENCES.signedOut,
	offer: 'sign-in'
};
const SOMEONE_ELSE: SaveFailure = {
	outcome: 'someone-else',
	title,
	sentence: SENTENCES.someoneElse,
	offer: 'reload'
};

/** Whether the session had ended when the app answered: a redirect to Sign in, or a 401. Nothing was saved then. */
export function signedOut(result: ActionResult): boolean {
	if (result.type === 'redirect')
		return new URL(result.location, location.href).pathname === '/login';
	return (result.type === 'error' ? (result.status ?? result.error.status) : result.status) === 401;
}

/**
 * What to tell the person of an action's `result`, or undefined for a save or a refusal (`fail`), which the page words
 * itself. `online` is `navigator.onLine` as the button was pressed.
 */
export function saveFailure(result: ActionResult, online: boolean): SaveFailure | undefined {
	if (result.type === 'success' || result.type === 'failure') return undefined;
	if (signedOut(result)) return SIGNED_OUT;
	if (result.type === 'redirect') return undefined;
	return result.status === undefined && !online ? OFFLINE : SERVER_ERROR;
}

/** Asks who is signed in now, before a save goes on after the session ended: undefined when `username` is back. */
export async function whoIsBack(
	username: string | undefined,
	online: boolean
): Promise<SaveFailure | undefined> {
	try {
		const res = await fetch('/api/session');
		if (res.status === 401) return SIGNED_OUT;
		if (!res.ok) return SERVER_ERROR;
		const now = (await res.json()) as { username?: string };
		return now.username !== undefined && now.username === username ? undefined : SOMEONE_ELSE;
	} catch {
		return online ? SERVER_ERROR : OFFLINE;
	}
}

/** Where a failed save is told: an open FormSheet, or a FormFrame that is a page. */
export type FormPlace = { sheet: boolean; fail(told: Told): void };
// The last one is the one in front: a sheet lies over the page that opened it.
const places: FormPlace[] = [];

/** Called by an open FormSheet and by FormFrame as a page, so a failure reaches them; the returned function lets go. */
export function registerForm(place: FormPlace): () => void {
	places.push(place);
	return () => {
		places.splice(places.indexOf(place), 1);
	};
}

/** The form in front, if one is open. */
export const frontForm = () => places.at(-1);

/** Tells a failure at the form that was sent, or in a toast once that form is gone. */
export function tell(place: FormPlace | undefined, told: Told): void {
	if (place && places.includes(place)) place.fail(told);
	else toastFailure(told);
}

/** Tells a failure that has no place on the page, with Try again when `retry` is given, or the Sign in it offers. */
export function toastFailure({ title, sentence, offer }: Told, retry?: () => void): void {
	toast.dismiss();
	toast.failure(`${title} ${sentence}`, offer === 'sign-in' ? { signIn: true } : { retry });
}

/**
 * A save that did not happen: the form in front, in a sheet or as a page (`FormFrame`), keeps every value and shows an
 * alert until the next submit; with no such form, a toast says it. `reason` is a sentence, which "Couldn't save."
 * leads, or what `saveFailure` returned.
 */
export function failedSave(reason: string | SaveFailure): void {
	tell(frontForm(), typeof reason === 'string' ? { title, sentence: reason } : reason);
}
