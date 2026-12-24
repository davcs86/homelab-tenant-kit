import { createHash, randomBytes } from 'node:crypto';
import { Code, ConnectError } from '@connectrpc/connect';
import { timestampDate } from '@bufbuild/protobuf/wkt';
import type { Cookies, RequestEvent } from '@sveltejs/kit';
import type { ApiClient } from '../client.js';
import { sessionCookie } from '../cookie.js';
import { deviceLabel } from '../device-label.js';
import { lastManagerRefused } from '../errors.js';
import {
	createRelyingParty,
	same,
	type OidcConfig,
	type Purpose,
	type RefusalCode,
	type RelyingParty
} from './relying-party.js';
import { MIN_SEAL_KEY_LENGTH, seal, unseal } from './seal.js';

export type OidcFlowConfig = OidcConfig & {
	/** The tenant's name: the transaction cookie is `__Host-<appName>_oidc`. */
	appName: string;
	/** Seals the transaction cookie; a generated secret of at least 32 characters. */
	sealKey: string;
};

/** Why a callback ended without a session; the UI turns each into its own message. */
export type OidcFailure =
	| 'link_required'
	| 'no_access'
	| 'already_linked'
	| 'last_manager'
	| 'session_ended'
	| 'unavailable'
	/** The provider said nothing of the person's groups, so their roles are unknown: nothing was asked or written. */
	| 'no_groups'
	/** The sign-in was interrupted or replaced (another tab, a replay, an expired or missing transaction): start again. */
	| 'retry'
	| 'failed';

export type OidcOutcome =
	| { ok: true; purpose: Purpose; to: string }
	/** `to`, for a tenant purpose only: its return path with `sso=<reason>` added, where the tenant's page says why. */
	| { ok: false; purpose: Purpose | null; reason: OidcFailure; to?: string };

/** What a tenant purpose's sign-in proved, as the provider's claims name it; `auth_time` in unix seconds. */
export type OidcClaims = {
	iss: string;
	sub: string;
	preferred_username: string;
	groups: string[];
	auth_time: number;
};

export type OidcFlow = {
	/**
	 * Sets the transaction cookie and returns the provider's authorization URL, or null when it cannot be reached. A
	 * tenant purpose needs `returnTo`, a same-origin path: null without one.
	 */
	start(event: RequestEvent, purpose: Purpose, returnTo?: string | null): Promise<string | null>;
	/**
	 * Completes the flow on the callback: verifies, asks the API for a session, sets the session cookie. For a tenant
	 * purpose it asks the API nothing: it seals the claims into a cookie for the return path instead.
	 */
	callback(event: RequestEvent, api: ApiClient): Promise<OidcOutcome>;
	/**
	 * The claims the tenant purpose `name` sealed for this page, opened once: the cookie is cleared and its value spent
	 * in this process. Null when absent, expired, of another purpose or page, tampered with or already opened.
	 */
	claims(event: RequestEvent, name: string): OidcClaims | null;
};

type Transaction = {
	v: 1;
	purpose: Purpose;
	state: string;
	nonce: string;
	verifier: string;
	startedAt: number;
	returnTo: string;
	binding: string | null;
	exp: number;
};

const TXN_MAX_AGE_S = 600;
const CLAIMS_MAX_AGE_S = 300;
// A browser keeps a cookie of at most 4096 bytes, name and value; claims that do not fit are refused, never cut.
const CLAIMS_MAX_BYTES = 4000;
// A tenant purpose's name: it is part of its cookie's name.
const TENANT_NAME = /^[a-z][a-z0-9-]{0,31}$/;
// A return path a cookie's Path can name as written: RFC 3986 path characters without ';' and ','.
const COOKIE_PATH = /^\/[A-Za-z0-9\-._~%!$&'()*+=:@/]*$/;
const AUTH_PATH = '/auth';
// __Host-: no Domain and Path=/, so a sibling subdomain cannot plant or overwrite it.
// The callback is a top-level navigation from the provider's site: Lax lets the cookie through on it.
const TXN_ATTRIBUTES = { path: '/', httpOnly: true, secure: true, sameSite: 'lax' } as const;
const MAX_CONSUMED = 10_000;
const RETRY_CODES = new Set<RefusalCode>(['state']);
const UNAVAILABLE_CODES = new Set<RefusalCode>(['discovery', 'jwks']);

const binding = (token: string) => createHash('sha256').update(token, 'utf8').digest('base64url');

const isTenant = (p: unknown): p is { tenant: string } =>
	typeof p === 'object' &&
	p !== null &&
	Object.keys(p).length === 1 &&
	typeof (p as { tenant?: unknown }).tenant === 'string' &&
	TENANT_NAME.test((p as { tenant: string }).tenant);

function tenantName(name: string): string {
	if (!TENANT_NAME.test(name))
		throw new Error(
			'a tenant purpose is named by 1 to 32 of a-z, 0-9 and -, starting with a letter'
		);
	return name;
}

/** A tenant purpose's sealed claims: bound to its purpose, its page's path, an expiry and an id spent once. */
type SealedClaims = OidcClaims & { v: 1; purpose: string; path: string; id: string; exp: number };

function isSealedClaims(v: unknown): v is SealedClaims {
	if (typeof v !== 'object' || v === null) return false;
	const c = v as Record<string, unknown>;
	const str = (x: unknown) => typeof x === 'string' && x !== '';
	return (
		c.v === 1 &&
		str(c.purpose) &&
		str(c.path) &&
		str(c.id) &&
		typeof c.exp === 'number' &&
		str(c.iss) &&
		str(c.sub) &&
		typeof c.preferred_username === 'string' &&
		Array.isArray(c.groups) &&
		c.groups.every((g) => typeof g === 'string') &&
		typeof c.auth_time === 'number'
	);
}

/** The path as SvelteKit reads it to find its route. */
function routePath(pathname: string): string {
	try {
		return decodeURI(pathname);
	} catch {
		return pathname;
	}
}

/**
 * `value` as a path on `origin`, or `fallback`: a full URL, a protocol-relative or backslash path, a control
 * character or a path under /auth/ is never returned, nor one that dot segments or its encoding turn into one of these.
 */
export function safeReturnTo(
	value: string | null | undefined,
	origin: string,
	fallback = '/'
): string {
	if (
		!value ||
		value.length > 2048 ||
		!value.startsWith('/') ||
		/^\/[/\\]/.test(value) ||
		value.includes('\\') ||
		[...value].some((c) => c.charCodeAt(0) < 0x20 || c.charCodeAt(0) === 0x7f)
	) {
		return fallback;
	}
	if (!URL.canParse(value, origin)) return fallback;
	const u = new URL(value, origin);
	// Without its dot segments a path can start with two slashes, and then names another host.
	if (
		u.origin !== new URL(origin).origin ||
		u.pathname.startsWith('//') ||
		routePath(u.pathname).startsWith(`${AUTH_PATH}/`)
	) {
		return fallback;
	}
	return u.pathname + u.search + u.hash;
}

function isTransaction(v: unknown, nowS: number): v is Transaction {
	if (typeof v !== 'object' || v === null) return false;
	const t = v as Record<string, unknown>;
	const str = (x: unknown) => typeof x === 'string' && x !== '';
	return (
		t.v === 1 &&
		(t.purpose === 'login' || t.purpose === 'link' || isTenant(t.purpose)) &&
		str(t.state) &&
		str(t.nonce) &&
		str(t.verifier) &&
		typeof t.startedAt === 'number' &&
		typeof t.returnTo === 'string' &&
		(t.binding === null || str(t.binding)) &&
		(t.purpose !== 'link' || str(t.binding)) &&
		typeof t.exp === 'number' &&
		t.exp > nowS
	);
}

// One fixed shape: an enumerated code, never a URL, claim, token or value.
function logRefusal(
	code:
		| RefusalCode
		| 'transaction'
		| 'replay'
		| 'binding'
		| 'return_to'
		| 'claims_size'
		| 'claims_cookie'
		| OidcFailure
): void {
	console.warn(JSON.stringify({ level: 'warn', msg: 'sso refused', code }));
}

export function createOidcFlow(
	config: OidcFlowConfig,
	deps: { rp?: RelyingParty; fetch?: typeof globalThis.fetch; now?: () => number } = {}
): OidcFlow {
	if (config.sealKey.length < MIN_SEAL_KEY_LENGTH)
		throw new Error('the seal key must be at least 32 characters');
	const now = deps.now ?? Date.now;
	const rp = deps.rp ?? createRelyingParty(config, { fetch: deps.fetch, now });
	const cookieName = `__Host-${config.appName}_oidc`;
	// A tenant purpose's cookie is for its page's path, so it cannot be __Host-; it is sealed, so a planted one opens
	// nothing.
	const claimsCookie = (name: string) => `__Secure-${config.appName}_sso_${name}`;
	const claimsAttributes = (path: string) => ({ ...TXN_ATTRIBUTES, path });
	// Single use: a transaction's state is spent at its first callback, whatever the outcome.
	const consumed = new Map<string, number>();
	// Single use in this process: a claims cookie's id is spent at its first opening.
	const opened = new Map<string, number>();

	const spend = (
		state: string,
		exp: number,
		nowS: number,
		spent: Map<string, number> = consumed
	): boolean => {
		if (spent.has(state)) return false;
		if (spent.size >= MAX_CONSUMED) {
			for (const [s, e] of spent) if (e <= nowS) spent.delete(s);
			// Still full: the oldest go; the provider's single-use code still refuses their replay.
			for (const s of spent.keys()) {
				if (spent.size < MAX_CONSUMED) break;
				spent.delete(s);
			}
		}
		spent.set(state, exp);
		return true;
	};

	const clear = (cookies: Cookies) => cookies.delete(cookieName, { ...TXN_ATTRIBUTES });

	return {
		async start(event, purpose, returnTo) {
			if (typeof purpose === 'object') {
				purpose = { tenant: tenantName(purpose.tenant) };
				// A same-origin path only, as every return path, with no fallback; the claims cookie is set for it, so it
				// must be one a cookie's Path can name.
				const to = safeReturnTo(returnTo, config.origin, '');
				if (!to || !COOKIE_PATH.test(new URL(to, config.origin).pathname)) {
					logRefusal('return_to');
					return null;
				}
			}
			let bound: string | null = null;
			if (purpose === 'link') {
				const token = sessionCookie.read(event.cookies, config.appName);
				if (token === undefined) return null;
				bound = binding(token);
			}
			const s = await rp.start(purpose);
			if (!s) {
				logRefusal('discovery');
				return null;
			}
			const nowS = Math.floor(now() / 1000);
			const txn: Transaction = {
				v: 1,
				purpose,
				state: s.state,
				nonce: s.nonce,
				verifier: s.verifier,
				startedAt: nowS,
				returnTo: safeReturnTo(returnTo, config.origin, purpose === 'link' ? '/account' : '/'),
				binding: bound,
				exp: nowS + TXN_MAX_AGE_S
			};
			event.cookies.set(cookieName, seal(config.sealKey, txn), {
				...TXN_ATTRIBUTES,
				maxAge: TXN_MAX_AGE_S
			});
			return s.url;
		},

		async callback(event, api) {
			const nowS = Math.floor(now() / 1000);
			const raw = unseal(config.sealKey, event.cookies.get(cookieName));
			clear(event.cookies);
			if (!isTransaction(raw, nowS)) {
				logRefusal('transaction');
				return { ok: false, purpose: null, reason: 'retry' };
			}
			const txn = raw;
			const fail = (
				code: Parameters<typeof logRefusal>[0],
				reason: OidcFailure = 'failed'
			): OidcOutcome => {
				logRefusal(code);
				if (!isTenant(txn.purpose)) return { ok: false, purpose: txn.purpose, reason };
				const back = new URL(txn.returnTo, config.origin);
				back.searchParams.set('sso', reason);
				return {
					ok: false,
					purpose: txn.purpose,
					reason,
					to: back.pathname + back.search + back.hash
				};
			};
			if (!spend(txn.state, txn.exp, nowS)) return fail('replay', 'retry');
			const current = sessionCookie.read(event.cookies, config.appName);
			if (
				txn.purpose === 'link' &&
				(current === undefined || !same(binding(current), txn.binding!))
			) {
				return fail('binding', 'session_ended');
			}
			const r = await rp.finish(event.url, txn);
			if (!r.ok)
				return fail(
					r.code,
					r.code === 'no_groups'
						? 'no_groups'
						: RETRY_CODES.has(r.code)
							? 'retry'
							: UNAVAILABLE_CODES.has(r.code)
								? 'unavailable'
								: 'failed'
				);
			if (isTenant(txn.purpose)) {
				// The person proved who they are, nothing more: the tenant's page decides, in its own RPC.
				const path = new URL(txn.returnTo, config.origin).pathname;
				const name = claimsCookie(txn.purpose.tenant);
				const sealed: SealedClaims = {
					v: 1,
					purpose: txn.purpose.tenant,
					path,
					id: randomBytes(16).toString('base64url'),
					exp: nowS + CLAIMS_MAX_AGE_S,
					iss: r.proven.issuer,
					sub: r.proven.subject,
					preferred_username: r.proven.username,
					groups: r.proven.groups,
					auth_time: r.authTime!
				};
				const value = seal(config.sealKey, sealed, 'claims');
				if (name.length + value.length > CLAIMS_MAX_BYTES) return fail('claims_size');
				event.cookies.set(name, value, { ...claimsAttributes(path), maxAge: CLAIMS_MAX_AGE_S });
				return { ok: true, purpose: txn.purpose, to: txn.returnTo };
			}
			let res;
			try {
				res = await api.forService(event).session.createOIDCSession({
					...r.proven,
					linkSessionToken: txn.purpose === 'link' ? current : '',
					deviceLabel: deviceLabel(event.request.headers.get('user-agent') ?? '')
				});
			} catch (err) {
				const code = err instanceof ConnectError ? err.code : Code.Unknown;
				if (code === Code.AlreadyExists) {
					return fail(
						txn.purpose === 'link' ? 'already_linked' : 'link_required',
						txn.purpose === 'link' ? 'already_linked' : 'link_required'
					);
				}
				if (code === Code.PermissionDenied) return fail('no_access', 'no_access');
				if (code === Code.Unauthenticated) return fail('session_ended', 'session_ended');
				if (lastManagerRefused(err)) return fail('last_manager', 'last_manager');
				if (code === Code.Unavailable || code === Code.DeadlineExceeded || code === Code.Unknown) {
					return fail('unavailable', 'unavailable');
				}
				return fail('failed');
			}
			if (!res.sessionToken || !res.expiresAt) return fail('failed');
			sessionCookie.set(
				event.cookies,
				res.sessionToken,
				timestampDate(res.expiresAt),
				config.appName
			);
			// A sign-in replaces the browser's session; ending the old one is best effort. A link's was ended by the API.
			if (txn.purpose === 'login' && current !== undefined) {
				await api
					.forService(event)
					.session.signOut({ sessionToken: current })
					.catch(() => {});
			}
			return { ok: true, purpose: txn.purpose, to: txn.returnTo };
		},

		claims(event, name) {
			const cookie = claimsCookie(tenantName(name));
			const value = event.cookies.get(cookie);
			if (value === undefined) return null;
			// Cleared whatever it holds; the browser sent it on this path, which its own Path is a prefix of.
			event.cookies.delete(cookie, claimsAttributes(event.url.pathname));
			const nowS = Math.floor(now() / 1000);
			const c = unseal(config.sealKey, value, 'claims');
			if (
				!isSealedClaims(c) ||
				c.purpose !== name ||
				c.path !== event.url.pathname ||
				c.exp <= nowS ||
				!spend(c.id, c.exp, nowS, opened)
			) {
				logRefusal('claims_cookie');
				return null;
			}
			return {
				iss: c.iss,
				sub: c.sub,
				preferred_username: c.preferred_username,
				groups: c.groups,
				auth_time: c.auth_time
			};
		}
	};
}
