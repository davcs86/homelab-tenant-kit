import type { SubmitFunction } from '$app/forms';
import { page } from '$app/state';
import { toast } from '../components/toaster/toast.js';
import { SENTENCES } from '../sentences.js';
import { giveKey, keySpent } from './idempotency-key.js';
import { loadAgain } from './load-again.js';
import { frontForm, sheetsClosed } from './places.js';
import { awayFailure, signedOut, tell, unanswered, whoIsBack } from './save-failure.js';
import { stillAt } from './still-at.js';
import { isStored, keepTyped, sending } from './typed.js';

/** The submission each form waits for, by the controller SvelteKit gave it. */
const waiting = new WeakMap<HTMLFormElement, AbortController>();
/** Each form whose save met an ended session, with the person who filled it in. */
const left = new WeakMap<HTMLFormElement, string | undefined>();
const username = () => (page.data as { user?: { username?: string } }).user?.username;

/**
 * A submit function that sends its form once: while an answer is awaited, another submit of the same form is cancelled
 * and the button that sent it is `aria-busy` and `aria-disabled`, with its label and the focus. `savedAs` has it built
 * in; a helper of your own, or a page's submit function around `savedAs`, is wrapped in it:
 * `use:enhance={once(submit)}`. After an answer that the session had ended, the next submit first asks who is signed in
 * now (GET /api/session), and sends nothing unless the same person is back.
 *
 * A form with a hidden field `idempotency-key` sends a key of its own in it: one per opening, until its save is stored.
 *
 * The `update` it hands on moves nobody: when the person has left the form before the answer, the page they are on now
 * loads again, or a toast says what did not work; under a sheet it waits for the sheet. It never replaces what was
 * typed since the form was sent.
 */
export function once(submit: SubmitFunction): SubmitFunction {
	return async (input) => {
		const { formElement, controller, submitter } = input;
		const sent = waiting.get(formElement);
		if (sent === controller) return submit(input);
		if (sent) {
			input.cancel();
			return;
		}
		waiting.set(formElement, controller);
		submitter?.setAttribute('aria-busy', 'true');
		submitter?.setAttribute('aria-disabled', 'true');
		const end = () => {
			if (waiting.get(formElement) !== controller) return;
			waiting.delete(formElement);
			submitter?.removeAttribute('aria-busy');
			submitter?.removeAttribute('aria-disabled');
		};
		// SvelteKit calls nothing back for a submit that was cancelled or aborted.
		controller.signal.addEventListener('abort', end, { once: true });
		const place = frontForm();
		const online = navigator.onLine;
		const here = stillAt(formElement);
		const { search } = page.url;
		const since = sending(formElement);
		if (left.has(formElement)) {
			const failure = await whoIsBack(left.get(formElement), online);
			if (failure) {
				tell(place, failure);
				input.cancel();
				end();
				return;
			}
			left.delete(formElement);
		}
		giveKey(formElement, input.formData);
		let cancelled = false;
		let after: Awaited<ReturnType<SubmitFunction>>;
		try {
			after = await submit({
				...input,
				cancel: () => {
					cancelled = true;
					input.cancel();
				}
			});
		} catch (err) {
			end();
			throw err;
		}
		if (cancelled) {
			end();
			return;
		}
		return async (opts) => {
			const failure = awayFailure(opts.result, online);
			if (signedOut(opts.result)) left.set(formElement, username());
			if (!failure) {
				isStored(formElement, since);
				keySpent(formElement);
			}
			if (unanswered(opts.result, online)) {
				if (!(await here())) loadAgain();
				else if (place) place.unanswered = true;
			}
			const update: typeof opts.update = async (how) => {
				if (!place?.sheet) await sheetsClosed();
				if (await here()) {
					const navigate = page.url.search === search && how?.navigate !== false;
					await keepTyped(() => opts.update({ ...how, navigate }), formElement, since);
					return;
				}
				// A 404 is the record gone (deleted elsewhere): the list they may be on now shows it no more.
				const gone = opts.result.type === 'error' && opts.result.status === 404;
				if (gone) toast.failure(SENTENCES.deletedElsewhere);
				else if (failure) toast.failure(failure);
				if (gone || !failure) loadAgain();
			};
			try {
				await (after ? after({ ...opts, update }) : update());
			} finally {
				end();
			}
		};
	};
}
