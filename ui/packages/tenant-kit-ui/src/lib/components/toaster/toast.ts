import { untrack } from 'svelte';
import { toast as sonner } from 'svelte-sonner';
import type { SaveFailure } from '../../patterns/save-failure.js';
import FailureToast from './failure-toast.svelte';

/** How long a toast stays (DESIGN §8.1); a failure that offers Try again stays longer. */
export const TOAST_MS = 6000;
export const FAILURE_TOAST_MS = 9000;

/**
 * A write that failed and has no place on the page: an alert toast for 9 s, with Try again (`retry`) or Sign in, which
 * a `saveFailure` brings itself.
 */
function failure(
	message: string | Pick<SaveFailure, 'title' | 'sentence' | 'offer'>,
	{ retry, signIn }: { retry?: () => void; signIn?: boolean } = {}
): string | number {
	const told = typeof message === 'string' ? undefined : message;
	const words = typeof message === 'string' ? message : `${message.title} ${message.sentence}`;
	return sonner.custom(FailureToast, {
		duration: FAILURE_TOAST_MS,
		componentProps: {
			message: words,
			retry,
			signIn: signIn ?? told?.offer === 'sign-in'
		}
	});
}

type Id = string | number | undefined;

/** One toast at a time (PATTERNS P3): the new one clears the others. */
function alone<A extends never[]>(show: (...args: A) => Id): (...args: A) => Id {
	return (...args) => {
		const id = show(...args);
		for (const other of untrack(sonner.getActiveToasts))
			if (other.id !== id) sonner.dismiss(other.id);
		return id;
	};
}

/** svelte-sonner's `toast`, which clears the toast before it, and `toast.failure`. */
export const toast = Object.assign(alone(sonner), {
	...sonner,
	message: alone(sonner.message),
	success: alone(sonner.success),
	info: alone(sonner.info),
	warning: alone(sonner.warning),
	error: alone(sonner.error),
	loading: alone(sonner.loading),
	custom: alone(sonner.custom),
	promise: alone(sonner.promise),
	failure: alone(failure)
}) as typeof sonner & { failure: typeof failure };
