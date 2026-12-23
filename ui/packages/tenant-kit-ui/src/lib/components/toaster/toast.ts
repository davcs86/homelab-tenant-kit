import { untrack } from 'svelte';
import { toast as sonner } from 'svelte-sonner';
import type { SaveFailure } from '../../patterns/save-failure.js';
import FailureToast from './failure-toast.svelte';

/** How long a toast stays (DESIGN §8.1); a failure that offers Try again stays longer. */
export const TOAST_MS = 6000;
export const FAILURE_TOAST_MS = 9000;

/**
 * A write that failed and has no place on the page: an alert toast for 9 s, with Try again (`retry`) or the Sign in of
 * a `saveFailure`.
 */
function failure(
	message: string | Pick<SaveFailure, 'title' | 'sentence' | 'offer'>,
	{ retry }: { retry?: () => void } = {}
): string | number {
	const told = typeof message === 'string' ? { title: '', sentence: message } : message;
	return sonner.custom(FailureToast, {
		duration: FAILURE_TOAST_MS,
		componentProps: {
			message: `${told.title} ${told.sentence}`.trim(),
			retry,
			signIn: 'offer' in told && told.offer === 'sign-in'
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
