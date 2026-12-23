import type { SubmitFunction } from '$app/forms';
import { page } from '$app/state';
import { frontForm } from './places.js';
import { signedOut, tell, unanswered, whoIsBack } from './save-failure.js';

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
			if (signedOut(opts.result)) left.set(formElement, username());
			if (place && unanswered(opts.result, online)) place.unanswered = true;
			try {
				await (after ? after(opts) : opts.update());
			} finally {
				end();
			}
		};
	};
}
