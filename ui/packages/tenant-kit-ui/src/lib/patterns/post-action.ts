import { deserialize, type ActionResult } from '$app/forms';
import { page } from '$app/state';
import { PERSON_PARAM } from './person-param.js';

/** An action's address, or its query, with the mark of the person the page was rendered for, if its layout gives one. */
export function withPerson(address: string): string {
	const mark = (page.data as { tenantkitPerson?: string }).tenantkitPerson;
	return mark ? `${address}${address.includes('?') ? '&' : '?'}${PERSON_PARAM}=${mark}` : address;
}

/**
 * Posts `data` to a form action from a page's own code, and returns its result as `use:enhance` would, for
 * `saveFailure`. As with `once`, nothing is done when somebody else has signed in since the page was rendered.
 */
export async function postAction<
	Success extends Record<string, unknown> | undefined = Record<string, unknown>,
	Failure extends Record<string, unknown> | undefined = Record<string, unknown>
>(action: string, data: Record<string, string> = {}): Promise<ActionResult<Success, Failure>> {
	const body = new FormData();
	for (const [name, value] of Object.entries(data)) body.set(name, value);
	let status = 500;
	try {
		const res = await fetch(withPerson(action), {
			method: 'POST',
			body,
			headers: { 'x-sveltekit-action': 'true' }
		});
		status = res.status;
		const result = deserialize<Success, Failure>(await res.text());
		if (result.type === 'error' || result.type === 'failure') result.status = status;
		return result;
	} catch {
		// No answer, or not the app's: also one that was cut, though its status says that it went well.
		return { type: 'error', error: { status: status < 400 ? 500 : status, message: '' } };
	}
}
