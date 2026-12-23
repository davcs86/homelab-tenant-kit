import type { ActionResult } from '$app/forms';
import { toast } from '../components/toaster/toast.js';
import { SENTENCES } from '../sentences.js';
import { frontForm, isOpen, type FormPlace, type Told } from './places.js';

/**
 * A save that failed, in the fixed words of DESIGN §8.2: which outcome it is, what an alert or a toast says of it, and
 * the step it offers, if there is one. After `no-answer` nobody can tell whether it was stored.
 */
export type SaveFailure = {
	outcome: 'offline' | 'server-error' | 'no-answer' | 'conflict' | 'signed-out' | 'someone-else';
	title: string;
	sentence: string;
	offer?: 'sign-in' | 'reload';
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
const NOT_ACCEPTED: Told = { title, sentence: SENTENCES.notAccepted };
const NO_ANSWER: SaveFailure = {
	outcome: 'no-answer',
	title: 'No answer.',
	sentence: "We can't tell whether it worked. Check before you try again."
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
	const status = result.status ?? result.error.status;
	// A request of the browser that failed is a 500 without a status of its own.
	if (result.status === undefined && status === 500) return online ? NO_ANSWER : OFFLINE;
	// The app's own sentence says why, such as that it was saved before with other values.
	if (status === 409 && result.error.message)
		return { outcome: 'conflict', title, sentence: result.error.message };
	return status === 502 || status === 504 ? NO_ANSWER : SERVER_ERROR;
}

/** Whether nobody can tell that a save was stored: no answer, or a refusal (`fail`) that says so itself. */
export function unanswered(result: ActionResult, online: boolean): boolean {
	return result.type === 'failure'
		? result.status === 504
		: saveFailure(result, online)?.outcome === 'no-answer';
}

/**
 * What a toast says of an answer whose form the person has left: undefined for a save. A refusal's own words need the
 * form they are about.
 */
export function awayFailure(result: ActionResult, online: boolean): Told | undefined {
	if (unanswered(result, online)) return NO_ANSWER;
	if (result.type !== 'failure') return saveFailure(result, online);
	return result.status < 500 ? NOT_ACCEPTED : SERVER_ERROR;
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

/** Tells a failure at the form that was sent, or in a toast once that form is gone. */
export function tell(place: FormPlace | undefined, told: Told): void {
	if (place && isOpen(place)) place.fail(told);
	else toast.failure(told);
}

/**
 * A save that did not happen: the form in front, in a sheet or as a page (`FormFrame`), keeps every value and shows an
 * alert until the next submit; with no such form, a toast says it. `reason` is a sentence, which "Couldn't save."
 * leads, or what `saveFailure` returned.
 */
export function failedSave(reason: string | SaveFailure): void {
	tell(frontForm(), typeof reason === 'string' ? { title, sentence: reason } : reason);
}
