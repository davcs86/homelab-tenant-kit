import { toast as sonner } from 'svelte-sonner';
import FailureToast from './failure-toast.svelte';

/** How long a toast stays (DESIGN §8.1); a failure that offers Try again stays longer. */
export const TOAST_MS = 6000;
export const FAILURE_TOAST_MS = 9000;

/** A write that failed with no sheet open: an alert toast with Try again, for 9 s. */
function failure(message: string, { retry }: { retry: () => void }): string | number {
	return sonner.custom(FailureToast, {
		duration: FAILURE_TOAST_MS,
		componentProps: { message, retry }
	});
}

/** svelte-sonner's `toast`, and `toast.failure`. */
export const toast: typeof sonner & { failure: typeof failure } = Object.assign(
	(...args: Parameters<typeof sonner>) => sonner(...args),
	sonner,
	{ failure }
);
