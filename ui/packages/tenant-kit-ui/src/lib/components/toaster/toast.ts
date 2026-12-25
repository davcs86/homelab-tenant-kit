import { untrack } from 'svelte';
import { toast as sonner } from 'svelte-sonner';
import type { Told } from '../../patterns/places.js';
import FailureToast from './failure-toast.svelte';

/** How long a toast stays (DESIGN §8.1); a failure that offers Try again stays longer. */
export const TOAST_MS = 6000;
export const FAILURE_TOAST_MS = 9000;

/**
 * A write that failed and has no place on the page: an alert toast for 9 s, with Try again (`retry`) or the step that
 * a `saveFailure` offers.
 */
function failure(message: string | Told, { retry }: { retry?: () => void } = {}): string | number {
	const told: Told = typeof message === 'string' ? { title: '', sentence: message } : message;
	return sonner.custom(FailureToast, {
		duration: FAILURE_TOAST_MS,
		componentProps: {
			message: `${told.title} ${told.sentence}`.trim(),
			retry,
			offer: told.offer
		}
	});
}

/** Where a toast stands: 84 px up, or 15 px over a phone's tab bar that is higher than 69 px (larger text). */
export function toastOffset(tabBar = 0) {
	return { bottom: Math.max(84, tabBar + 15), left: 12, right: 12 };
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
