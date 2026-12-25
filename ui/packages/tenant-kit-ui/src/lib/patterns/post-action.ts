import { deserialize, type ActionResult } from '$app/forms';
import { page } from '$app/state';
import { PERSON_PARAM } from './person-param.js';

/**
 * An action's address, or its query, with the mark of the person the page was rendered for, if its layout gives one: in
 * the place of any that it holds, as the page's own address may, which a form without an action sends.
 */
export function withPerson(address: string): string {
	const mark = (page.data as { tenantkitPerson?: string }).tenantkitPerson;
	const [path, ...query] = address.split('?');
	const parts = query
		.join('?')
		.split('&')
		.filter((part) => part && !part.startsWith(`${PERSON_PARAM}=`));
	if (mark) parts.push(`${PERSON_PARAM}=${mark}`);
	return parts.length > 0 ? `${path}?${parts.join('&')}` : path;
}

/** What a page's own code or an Undo posts, by field name; a list is sent as a value for each of its entries. */
export type PostData = Record<string, string | string[]>;

/** `data` as a form sends it: a name and a value for each entry. */
export const fieldsOf = (data: PostData): [name: string, value: string][] =>
	Object.entries(data).flatMap(([name, value]) =>
		[value].flat().map((v): [string, string] => [name, v])
	);

/**
 * Posts `data` to a form action from a page's own code, and returns its result as `use:enhance` would, for
 * `saveFailure`. As with `once`, nothing is done when somebody else has signed in since the page was rendered.
 */
export async function postAction<
	Success extends Record<string, unknown> | undefined = Record<string, unknown>,
	Failure extends Record<string, unknown> | undefined = Record<string, unknown>
>(action: string, data: PostData = {}): Promise<ActionResult<Success, Failure>> {
	const body = new FormData();
	for (const [name, value] of fieldsOf(data)) body.append(name, value);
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
