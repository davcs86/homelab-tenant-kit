import { Code, ConnectError } from '@connectrpc/connect';
import { timestampDate } from '@bufbuild/protobuf/wkt';
import { json, type RequestEvent } from '@sveltejs/kit';
import type { Handle } from '@sveltejs/kit/hooks';
import type { ApiClient } from './client.js';
import { sessionCookie } from './cookie.js';
import { deviceLabel } from './device-label.js';
import { codeOf, toHttpError } from './errors.js';
import type { User } from './gen/tenantkit/identity/v1/session_pb.js';
import { PERSON_PARAM } from './person.js';

export type { User };

declare global {
	// eslint-disable-next-line @typescript-eslint/no-namespace -- SvelteKit declares App as a namespace
	namespace App {
		interface Locals {
			/** The signed-in user, or null; read from the API once, on first use in a request. */
			user: Promise<User | null>;
		}
	}
}

export const auth = {
	/** Signs in with a password and sets the session cookie; a refusal throws toHttpError's answer. */
	async signIn(
		event: RequestEvent,
		api: ApiClient,
		credentials: { username: string; password: string }
	): Promise<User> {
		const res = await api
			.forService(event)
			.session.signIn({
				...credentials,
				clientAddress: event.getClientAddress(),
				deviceLabel: deviceLabel(event.request.headers.get('user-agent') ?? '')
			})
			.catch((err: unknown) => {
				throw toHttpError(err);
			});
		if (!res.sessionToken || !res.expiresAt || !res.user)
			throw toHttpError(new ConnectError('incomplete sign-in response', Code.Internal));
		sessionCookie.set(event.cookies, res.sessionToken, timestampDate(res.expiresAt), api.appName);
		return res.user;
	},

	/** Revokes the session; the cookie is cleared even when the API cannot be reached. */
	async signOut(event: RequestEvent, api: ApiClient): Promise<void> {
		const token = sessionCookie.read(event.cookies, api.appName);
		sessionCookie.clear(event.cookies, api.appName);
		if (token === undefined) return;
		try {
			await api.forService(event).session.signOut({ sessionToken: token });
		} catch {
			// The browser is signed out either way; the session lapses at its expiry.
		}
	},

	/**
	 * The signed-in user, or null. An unreachable API throws a 503 and keeps the cookie. A sliding session's cookie is
	 * re-set to the expiry the API answers, so it follows the session's slide.
	 */
	async currentUser(event: RequestEvent, api: ApiClient): Promise<User | null> {
		const token = sessionCookie.read(event.cookies, api.appName);
		if (token === undefined) {
			if (event.cookies.get(sessionCookie.name(api.appName)) !== undefined) {
				sessionCookie.clear(event.cookies, api.appName);
			}
			return null;
		}
		try {
			const res = await api.forRequest(event).session.whoAmI({});
			if (res.user && res.sliding && res.expiresAt) {
				sessionCookie.set(event.cookies, token, timestampDate(res.expiresAt), api.appName);
			}
			return res.user ?? null;
		} catch (err) {
			if (err instanceof ConnectError && err.code === Code.Unauthenticated) {
				sessionCookie.clear(event.cookies, api.appName);
				return null;
			}
			// Nothing has run yet: no answer here is an API that is away, never an action without an answer.
			const away =
				err instanceof ConnectError &&
				[Code.Unavailable, Code.DeadlineExceeded].includes(codeOf(err));
			throw toHttpError(away ? new ConnectError(err.rawMessage, Code.Unavailable) : err);
		}
	},

	/**
	 * The mark of the person a page is rendered for, which `(app)/+layout.server.ts` gives tenant-kit-ui: always the
	 * session's own user, as `sessionHandle` compares it, also where the app's handle puts another in `event.locals`.
	 */
	async personMark(
		event: Pick<RequestEvent, 'request'>,
		api: ApiClient
	): Promise<string | undefined> {
		const user = await sessionUsers.get(event.request)?.();
		return user ? api.person.mark(user.id) : undefined;
	}
};

/** The user of each request's session, asked of the API at most once. */
const sessionUsers = new WeakMap<Request, () => Promise<User | null>>();

const SOMEONE_ELSE = 'Someone else is signed in on this device.';

/**
 * A `handle` that sets `event.locals.user`, asking the API at most once per request. A POST that carries the mark of
 * the person its page was rendered for (tenant-kit-ui sends it) is refused with 409 when somebody else is signed in now.
 */
export function sessionHandle(api: ApiClient): Handle {
	return async ({ event, resolve }) => {
		let user: Promise<User | null> | undefined;
		const sessionUser = () => (user ??= auth.currentUser(event, api));
		sessionUsers.set(event.request, sessionUser);
		Object.defineProperty(event.locals, 'user', {
			configurable: true,
			enumerable: true,
			get: sessionUser
		});
		const mark = event.request.method === 'POST' && event.url.searchParams.get(PERSON_PARAM);
		if (typeof mark === 'string') {
			// Before the app sees the address, which SvelteKit puts in the result.
			event.url.searchParams.delete(PERSON_PARAM);
			const now = await sessionUser();
			if (now && !api.person.is(mark, now.id))
				return json(
					{ type: 'error', error: { status: 409, message: SOMEONE_ELSE } },
					{ status: 409 }
				);
		}
		return resolve(event);
	};
}
