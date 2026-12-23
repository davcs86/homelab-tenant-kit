import { toast as sonner } from 'svelte-sonner';
import FailureToast from './failure-toast.svelte';

/** How long a toast stays (DESIGN §8.1); a failure that offers Try again stays longer. */
export const TOAST_MS = 6000;
export const FAILURE_TOAST_MS = 9000;

/** A write that failed and has no place on the page: an alert toast for 9 s, with Try again (`retry`) or Sign in. */
function failure(
	message: string,
	{ retry, signIn }: { retry?: () => void; signIn?: boolean } = {}
): string | number {
	return sonner.custom(FailureToast, {
		duration: FAILURE_TOAST_MS,
		componentProps: { message, retry, signIn }
	});
}

/** svelte-sonner's `toast`, and `toast.failure`. */
export const toast: typeof sonner & { failure: typeof failure } = Object.assign(
	(...args: Parameters<typeof sonner>) => sonner(...args),
	sonner,
	{ failure }
);
