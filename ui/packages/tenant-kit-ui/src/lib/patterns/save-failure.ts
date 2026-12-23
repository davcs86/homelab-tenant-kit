import type { ActionResult } from '$app/forms';
import { toast } from '../components/toaster/toast.js';
import { SENTENCES } from '../sentences.js';
import { frontForm, isOpen, type FormPlace, type Told } from './places.js';

/**
 * A save that failed, in the fixed words of DESIGN §8.2: which outcome it is, what an alert or a toast says of it, and
 * the step it offers, if there is one. After `no-answer` nobody can tell whether it was stored.
 */
export type SaveFailure = {
	outcome:
		| 'offline'
		| 'server-error'
		| 'no-answer'
		| 'too-many-attempts'
		| 'conflict'
		| 'signed-out'
		| 'someone-else';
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
const TOO_MANY_ATTEMPTS: SaveFailure = {
	outcome: 'too-many-attempts',
	title,
	sentence: SENTENCES.tooManyAttempts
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
function signedOut(result: ActionResult): boolean {
	if (result.type === 'redirect')
		return new URL(result.location, location.href).pathname === '/login';
	return (result.type === 'error' ? (result.status ?? result.error.status) : result.status) === 401;
}

/**
 * What to tell the person of an action's `result`, or undefined for a save or a refusal, which the page words itself: a
 * `fail` below 500, but for a 429. `online` is `navigator.onLine` as the button was pressed.
 */
export function saveFailure(result: ActionResult, online: boolean): SaveFailure | undefined {
	if (result.type === 'success') return undefined;
	if (result.type === 'failure' && result.status < 500 && result.status !== 429) return undefined;
	if (signedOut(result)) return SIGNED_OUT;
	// With an address of the app in full the browser followed it, so a proxy sent it: an action redirects with a path.
	if (result.type === 'redirect')
		return result.location.startsWith(`${location.origin}/`) ? SERVER_ERROR : undefined;
	const failed = result.type === 'error' ? result.error : undefined;
	const status = result.status ?? failed?.status ?? 500;
	const message = failed?.message;
	// A request of the browser that failed is a 500 without a status of its own.
	if (result.status === undefined && status === 500) return online ? NO_ANSWER : OFFLINE;
	if (status === 429) return TOO_MANY_ATTEMPTS;
	if (status === 409 && message === SENTENCES.someoneElse) return SOMEONE_ELSE;
	// The app's own sentence says why, such as that it was saved before with other values.
	if (status === 409 && message) return { outcome: 'conflict', title, sentence: message };
	// 423: the press before it, with the same key, still runs.
	return [423, 502, 504].includes(status) ? NO_ANSWER : SERVER_ERROR;
}

/** Whether nobody can tell that a save was stored. */
export const unanswered = (result: ActionResult, online: boolean): boolean =>
	saveFailure(result, online)?.outcome === 'no-answer';

/**
 * What a toast says of an answer whose form the person has left: undefined for a save. A refusal's own words need the
 * form they are about.
 */
export function awayFailure(result: ActionResult, online: boolean): Told | undefined {
	return saveFailure(result, online) ?? (result.type === 'failure' ? NOT_ACCEPTED : undefined);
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
