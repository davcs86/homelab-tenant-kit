import type { SubmitFunction } from '$app/forms';

/** The submission each form waits for, by the controller SvelteKit gave it. */
const waiting = new WeakMap<HTMLFormElement, AbortController>();

/**
 * A submit function that sends its form once: while an answer is awaited, another submit of the same form is cancelled
 * and the button that sent it is `aria-busy` and `aria-disabled`, with its label and the focus. `savedAs` has it built
 * in; a helper of your own, or a page's submit function around `savedAs`, is wrapped in it:
 * `use:enhance={once(submit)}`.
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
			try {
				await (after ? after(opts) : opts.update());
			} finally {
				end();
			}
		};
	};
}
