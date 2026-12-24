// The answer to a form that has left the page, or whose sheet was closed, before it came. SvelteKit would follow its
// redirect, draw its error page or hand it to the page shown by then, a recorded ride too: here a toast tells it.
import { toast } from '../../../src/lib/index.js';
import type { ActionResult } from '$app/forms';
import { refreshAll } from '$app/navigation';
import type { CardAnswer } from './card-form.svelte.js';

function reason(result: ActionResult): string {
	if (result.type === 'redirect') return 'Sign in, then try again.';
	if (result.type !== 'failure') return 'Try again.';
	const data = result.data as (CardAnswer & { error?: string }) | undefined;
	return (
		data?.stale ??
		data?.refused ??
		data?.error ??
		Object.values(data?.errors ?? {})[0] ??
		'Try again.'
	);
}

/** `saved` ("Ride renamed"), or `notSaved` ("Ride not renamed.") and the reason. */
export async function tellLate(
	result: ActionResult,
	words: { saved: string; notSaved: string }
): Promise<void> {
	const signedOut =
		result.type === 'redirect' && new URL(result.location, location.href).pathname === '/login';
	const saved = result.type === 'success' || (result.type === 'redirect' && !signedOut);
	if (saved) await refreshAll();
	toast.dismiss();
	toast(saved ? words.saved : `${words.notSaved} ${reason(result)}`);
}
