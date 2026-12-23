import { Code, ConnectError } from '@connectrpc/connect';
import { error, isHttpError, type HttpError } from '@sveltejs/kit';
import { AdminRefusal_Reason, AdminRefusalSchema } from './gen/tenantkit/identity/v1/admin_pb.js';
// The file of tenant-kit-ui, linked: this package does not depend on that one.
import { SENTENCES } from './sentences.js';

// Fixed texts: the API's own message never reaches the browser.
const ANSWERS: Partial<Record<Code, [number, string]>> = {
	[Code.InvalidArgument]: [400, 'The request is not valid'],
	[Code.NotFound]: [404, 'That no longer exists'],
	[Code.AlreadyExists]: [409, 'That name is already taken'],
	[Code.FailedPrecondition]: [409, 'That is not possible for this account'],
	[Code.Unauthenticated]: [401, 'Sign in to continue'],
	[Code.PermissionDenied]: [403, 'You do not have access to this'],
	[Code.ResourceExhausted]: [429, SENTENCES.tooManyAttempts],
	[Code.Unavailable]: [503, SENTENCES.serverError],
	// No answer, or only the time limit's: the API may have done it all the same.
	[Code.DeadlineExceeded]: [504, SENTENCES.noAnswer],
	// Two calls with one Idempotency-Key at once. No other code is 423: the caller makes the same call once more.
	[Code.Aborted]: [423, SENTENCES.serverError]
};
const OTHER: [number, string] = [500, SENTENCES.serverError];

// fetch rejects with a TypeError when the network fails; Connect reports it as unknown.
export const codeOf = (err: ConnectError) =>
	err.code === Code.Unknown && err.cause instanceof TypeError ? Code.Unavailable : err.code;

// The codes of a connection that was never made, so the API has not read the call.
const NOT_CONNECTED = new Set<unknown>([
	'ECONNREFUSED',
	'ENOTFOUND',
	'EAI_AGAIN',
	'EHOSTUNREACH',
	'ENETUNREACH',
	'UND_ERR_CONNECT_TIMEOUT'
]);

/** A connection that broke once it was made, before the whole answer was here. */
function answerLost(err: ConnectError): boolean {
	if (err.code !== Code.Unknown || !(err.cause instanceof TypeError)) return false;
	// A host with several addresses fails as an AggregateError, whose own code is only that of the first.
	const cause = err.cause.cause as { code?: unknown; errors?: { code?: unknown }[] } | undefined;
	return ![cause, ...(cause?.errors ?? [])].some((e) => NOT_CONNECTED.has(e?.code));
}

/** The SvelteKit error to throw for `err`, a failed API call, without the API's message. */
export function toHttpError(err: unknown): HttpError {
	if (isHttpError(err)) return err;
	const keyReused =
		err instanceof ConnectError &&
		err.code === Code.FailedPrecondition &&
		err.rawMessage === 'idempotency_key_reused';
	const [status, message] = keyReused
		? [409, SENTENCES.alreadySaved]
		: (err instanceof ConnectError &&
				ANSWERS[answerLost(err) ? Code.DeadlineExceeded : codeOf(err)]) ||
			OTHER;
	try {
		error(status, message);
	} catch (e) {
		return e as HttpError;
	}
}

/** Whether `err` is the API refusing a change that would leave no one able to manage users. */
export function lastManagerRefused(err: unknown): boolean {
	return (
		err instanceof ConnectError &&
		err.code === Code.FailedPrecondition &&
		err.findDetails(AdminRefusalSchema).some((d) => d.reason === AdminRefusal_Reason.LAST_MANAGER)
	);
}
