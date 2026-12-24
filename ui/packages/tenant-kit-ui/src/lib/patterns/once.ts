import type { SubmitFunction } from '$app/forms';
import { page } from '$app/state';
import { toast } from '../components/toaster/toast.js';
import { SENTENCES } from '../sentences.js';
import { giveKey, keySpent } from './idempotency-key.js';
import { loadAgain } from './load-again.js';
import { frontForm, sheetsClosed } from './places.js';
import { withPerson } from './post-action.js';
import { watchRequest } from './request-end.js';
import { awayFailure, unanswered } from './save-failure.js';
import { stillAt } from './still-at.js';
import { isStored, keepTyped, sending } from './typed.js';

/** The submission each form waits for, by the controller SvelteKit gave it. */
type Waiting = {
	controller: AbortController;
	/** The request, until its answer is taken. */
	request?: ReturnType<typeof watchRequest>;
	end: () => void;
};
const waiting = new WeakMap<HTMLFormElement, Waiting>();

/**
 * A submit function that sends its form once: while an answer is awaited, another submit of the same form is cancelled
 * and the button that sent it is `aria-busy` and `aria-disabled`, with its label and the focus. `savedAs` has it built
 * in; a helper of your own, or a page's submit function around `savedAs`, is wrapped in it:
 * `use:enhance={once(submit)}`. The kit's server lets the action run only for the person the page was rendered for.
 *
 * The guard ends with the function it returns. A submit function around it that never calls that one gets the form
 * back a second after the request has ended, so wrap that function too.
 *
 * A form with a hidden field `idempotency-key` sends a key of its own in it: one per opening, until its save is stored.
 *
 * The `update` it hands on moves nobody: when the person has left the form before the answer, the page they are on now
 * loads again, or a toast says what did not work; under a sheet it waits for the sheet. It never replaces what was
 * typed since the form was sent.
 */
export function once(submit: SubmitFunction): SubmitFunction {
	return async (input) => {
		const { action, formElement, controller, submitter } = input;
		const sent = waiting.get(formElement);
		if (sent?.controller === controller) return submit(input);
		// An answer that nobody took: a submit function of the app's own around this one never called it back.
		if (sent?.request?.over()) sent.end();
		else if (sent) {
			input.cancel();
			return;
		}
		submitter?.setAttribute('aria-busy', 'true');
		submitter?.setAttribute('aria-disabled', 'true');
		const end = () => {
			mine.request?.taken();
			if (waiting.get(formElement) !== mine) return;
			waiting.delete(formElement);
			submitter?.removeAttribute('aria-busy');
			submitter?.removeAttribute('aria-disabled');
		};
		const mine: Waiting = { controller, end };
		waiting.set(formElement, mine);
		// SvelteKit calls nothing back for a submit that was cancelled or aborted.
		controller.signal.addEventListener('abort', end, { once: true });
		const place = frontForm();
		const online = navigator.onLine;
		const here = stillAt(formElement);
		const { search } = page.url;
		const since = sending(formElement);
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
		const query = action.search;
		action.search = withPerson(query);
		mine.request = watchRequest(action, end);
		return async (opts) => {
			mine.request?.taken();
			action.search = query;
			const failure = awayFailure(opts.result, online);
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
