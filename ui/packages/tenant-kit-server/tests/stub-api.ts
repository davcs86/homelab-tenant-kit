import { createServer, type IncomingMessage } from 'node:http';
import type { AddressInfo } from 'node:net';
import { create, type MessageInitShape } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { Code, ConnectError } from '@connectrpc/connect';
import { connectNodeAdapter } from '@connectrpc/connect-node';
import type { RequestEvent } from '@sveltejs/kit';
import {
	AccessTokenService,
	AdminRefusal_Reason,
	AdminRefusalSchema,
	AdminService
} from '../src/gen/tenantkit/identity/v1/admin_pb.js';
import { SessionService, UserSchema } from '../src/gen/tenantkit/identity/v1/session_pb.js';
import { TestService } from './test-service.js';

export const INTERNAL_TOKEN = 'internal-token-of-at-least-32-characters';
export const USERNAME = 'ada';
export const PASSWORD = 'correct horse battery staple';
// The API's session token shape: 32 random bytes, base64url without padding.
export const SESSION_TOKEN = 'S'.repeat(42) + 'A';
export const OTHER_TOKEN = 'R'.repeat(42) + 'A';
export const OIDC_TOKEN = 'O'.repeat(42) + 'A';
export const EXPIRES_AT = new Date('2030-01-02T03:04:05Z');
export const CLIENT_ADDRESS = '203.0.113.7';
export const USER = create(UserSchema, { id: 'u1', username: USERNAME, roles: ['admin'] });

export type Seen = { procedure: string; headers: Record<string, string[]>; body: unknown };

const headersOf = (req: IncomingMessage) => {
	const out: Record<string, string[]> = {};
	for (let i = 0; i < req.rawHeaders.length; i += 2) {
		const name = req.rawHeaders[i].toLowerCase();
		(out[name] ??= []).push(req.rawHeaders[i + 1]);
	}
	return out;
};

const unimplemented = () => {
	throw new ConnectError('not in the stub', Code.Unimplemented);
};

/** An in-process SessionService, with a few admin and token methods, that records every request; `fail` makes every RPC fail with that code. */
export async function startStubApi() {
	const state = {
		healthy: true,
		fail: undefined as Code | undefined,
		// CreateOIDCSession's own refusal; lastManager adds the LAST_MANAGER detail.
		oidc: undefined as { code: Code; lastManager?: boolean } | undefined,
		// WhoAmI's session expiry and whether it slides; unset, it answers the user only.
		whoAmI: undefined as { expiresAt: Date; sliding: boolean } | undefined,
		// WhoAmI's user, unless it is USER.
		user: undefined as MessageInitShape<typeof UserSchema> | undefined,
		// TestService.Save: its answers by Idempotency-Key, and a hook that makes a call fail.
		saved: new Map<string, string>(),
		saveFail: undefined as
			((text: string, key: string | undefined) => ConnectError | undefined) | undefined,
		seen: [] as Seen[]
	};
	let current: Record<string, string[]> = {};
	const record = (procedure: string, body: unknown) => {
		state.seen.push({ procedure, headers: current, body });
		if (state.fail !== undefined) throw new ConnectError('secret internal detail', state.fail);
	};
	const handler = connectNodeAdapter({
		routes: (router) => {
			router.service(AdminService, {
				listRoles() {
					record('ListRoles', {});
					return { roles: [{ name: 'admin', permissions: ['tenantkit_users:read'] }] };
				},
				setUserDisabled(req) {
					record('SetUserDisabled', req);
					throw new ConnectError('no other manager', Code.FailedPrecondition, undefined, [
						{
							desc: AdminRefusalSchema,
							value: { reason: AdminRefusal_Reason.LAST_MANAGER }
						}
					]);
				},
				listUsers: unimplemented,
				createUser: unimplemented,
				resetPassword: unimplemented,
				assignRole: unimplemented,
				revokeRole: unimplemented,
				unlinkIdentity: unimplemented,
				relinkIdentity: unimplemented
			});
			router.service(AccessTokenService, {
				listTokens() {
					record('ListTokens', {});
					return { grantableScopes: ['items.read'] };
				},
				createToken: unimplemented,
				revokeToken: unimplemented
			});
			router.service(TestService, {
				getStatus() {
					record('GetStatus', {});
					return { text: 'up' };
				},
				ping(_req, ctx) {
					record('Ping', {});
					if (ctx.requestHeader.get('x-session-token') !== SESSION_TOKEN) {
						throw new ConnectError('no session', Code.Unauthenticated);
					}
					return { text: 'pong' };
				},
				save(req, ctx) {
					record('Save', req);
					if (ctx.requestHeader.get('x-session-token') !== SESSION_TOKEN) {
						throw new ConnectError('no session', Code.Unauthenticated);
					}
					const key = ctx.requestHeader.get('idempotency-key') ?? undefined;
					const failure = state.saveFail?.(req.text, key);
					if (failure) throw failure;
					const stored = key === undefined ? undefined : state.saved.get(key);
					if (stored !== undefined) {
						ctx.responseHeader.set('x-replayed', 'true');
						return { text: stored };
					}
					const text = `saved:${req.text}`;
					if (key !== undefined) state.saved.set(key, text);
					return { text };
				}
			});
			router.service(SessionService, {
				signIn(req) {
					record('SignIn', req);
					if (req.username !== USERNAME || req.password !== PASSWORD) {
						throw new ConnectError('invalid username or password', Code.Unauthenticated);
					}
					return {
						sessionToken: SESSION_TOKEN,
						expiresAt: timestampFromDate(EXPIRES_AT),
						user: USER
					};
				},
				signOut(req) {
					record('SignOut', req);
					return {};
				},
				whoAmI(_req, ctx) {
					record('WhoAmI', {});
					if (ctx.requestHeader.get('x-session-token') !== SESSION_TOKEN) {
						throw new ConnectError('no session', Code.Unauthenticated);
					}
					const w = state.whoAmI;
					const user = state.user ?? USER;
					return w
						? { user, expiresAt: timestampFromDate(w.expiresAt), sliding: w.sliding }
						: { user };
				},
				createOIDCSession(req) {
					record('CreateOIDCSession', req);
					const o = state.oidc;
					if (o) {
						throw new ConnectError(
							'secret internal detail',
							o.code,
							undefined,
							o.lastManager
								? [
										{
											desc: AdminRefusalSchema,
											value: { reason: AdminRefusal_Reason.LAST_MANAGER }
										}
									]
								: []
						);
					}
					return {
						sessionToken: OIDC_TOKEN,
						expiresAt: timestampFromDate(EXPIRES_AT),
						user: USER
					};
				},
				changePassword: unimplemented,
				listSessions: unimplemented,
				revokeSession: unimplemented
			});
		}
	});
	const server = createServer((req, res) => {
		if (req.url === '/healthz') {
			res.writeHead(state.healthy ? 200 : 503).end();
			return;
		}
		current = headersOf(req);
		handler(req, res);
	});
	// The client may reuse an idle connection at any time: a server that closes it by then resets the call.
	server.keepAliveTimeout = 0;
	await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
	const { port } = server.address() as AddressInfo;
	return {
		state,
		baseUrl: `http://127.0.0.1:${port}`,
		close: () => new Promise<void>((resolve) => server.close(() => resolve()))
	};
}

/** An address where nothing listens: every call fails as a network error. */
export const DOWN_URL = 'http://127.0.0.1:1';

export type CookieCall = { op: 'set' | 'delete'; name: string; value?: string; opts: object };

/** The parts of a RequestEvent this package reads, with cookies that record each change. */
export function fakeEvent(
	init: {
		cookies?: Record<string, string>;
		method?: string;
		headers?: Record<string, string>;
		url?: string;
		body?: string;
	} = {}
) {
	const jar = new Map(Object.entries(init.cookies ?? {}));
	const calls: CookieCall[] = [];
	const cookies = {
		get: (name: string) => jar.get(name),
		getAll: () => [...jar].map(([name, value]) => ({ name, value })),
		set(name: string, value: string, opts: object) {
			jar.set(name, value);
			calls.push({ op: 'set', name, value, opts });
		},
		delete(name: string, opts: object) {
			jar.delete(name);
			calls.push({ op: 'delete', name, opts });
		},
		serialize: () => ''
	};
	const request = new Request(init.url ?? 'https://app.example.test/page', {
		method: init.method ?? 'GET',
		headers: init.headers,
		body: init.body
	});
	const event = {
		cookies,
		request,
		url: new URL(request.url),
		locals: {},
		getClientAddress: () => CLIENT_ADDRESS
	} as unknown as RequestEvent;
	return { event, jar, calls };
}
