import {
	fromJson,
	toJson,
	type DescMethod,
	type DescService,
	type JsonValue
} from '@bufbuild/protobuf';
import { timestampDate } from '@bufbuild/protobuf/wkt';
import { Code, ConnectError } from '@connectrpc/connect';
import { json, type RequestEvent, type RequestHandler } from '@sveltejs/kit';
import type { ApiClient } from './client.js';
import { sessionCookie } from './cookie.js';
import { codeOf, toHttpError } from './errors.js';
import { refusalOf } from './refusal.js';

const MAX_ENTRIES = 50;
// The key table keeps rows 90 days; an older entry would replay as new.
const MAX_AGE_MS = 89 * 86_400_000;
const KEY = /^[A-Za-z0-9_-]{22,64}$/;
const NO_STORE = { 'cache-control': 'no-store' };

type OutboxUpload = {
	id: string;
	userId: string;
	method: string;
	body: JsonValue;
	createdAt: string;
};

type EntryResult = {
	id: string;
	result: 'applied' | 'duplicate' | 'refused' | 'retry' | 'server_error' | 'not_attempted';
	response?: JsonValue;
	refusal?: { name: string; field?: string };
	retryAfterSeconds?: number;
};

const reply = (data: unknown, status = 200) => json(data, { status, headers: NO_STORE });

const isRecord = (v: unknown): v is Record<string, unknown> =>
	typeof v === 'object' && v !== null && !Array.isArray(v);

const isUpload = (v: unknown): v is OutboxUpload =>
	isRecord(v) &&
	typeof v.id === 'string' &&
	typeof v.userId === 'string' &&
	typeof v.method === 'string' &&
	typeof v.createdAt === 'string' &&
	'body' in v;

// Canceled is a call aborted before an answer: not a refusal, so it is retried like a timeout.
const RETRY = new Set([
	Code.Canceled,
	Code.Unavailable,
	Code.DeadlineExceeded,
	Code.Aborted,
	Code.ResourceExhausted
]);
const SERVER_ERROR = new Set([Code.Internal, Code.Unknown, Code.DataLoss, Code.Unimplemented]);

type Target = { service: DescService; method: DescMethod };

/**
 * The kit's `/offline/identity` and `/offline/outbox` request handlers. `replay` lists the procedures
 * (`/package.Service/Method`) an outbox may replay, from the generated `replayProcedures`; `services` holds
 * their descriptors.
 */
export function offlineRoutes(options: {
	api: ApiClient;
	services: DescService[];
	replay: readonly string[];
}): { identity: RequestHandler; outbox: RequestHandler } {
	const { api } = options;
	const replayable = new Set(options.replay);
	const targets = new Map<string, Target>();
	for (const service of options.services)
		for (const method of service.methods) {
			const procedure = `/${service.typeName}/${method.name}`;
			if (replayable.has(procedure) && method.methodKind === 'unary')
				targets.set(procedure, { service, method });
		}

	async function identity(event: RequestEvent): Promise<Response> {
		const unauthenticated = () => reply({ error: 'unauthenticated' }, 401);
		if (sessionCookie.read(event.cookies, api.appName) === undefined) return unauthenticated();
		try {
			const res = await api.forRequest(event).session.whoAmI({});
			if (!res.user) return unauthenticated();
			return reply({
				userId: res.user.id,
				username: res.user.username,
				permissions: res.user.permissions,
				sessionExpiresAt: res.expiresAt ? timestampDate(res.expiresAt).toISOString() : null,
				sliding: res.sliding
			});
		} catch (err) {
			if (err instanceof ConnectError && err.code === Code.Unauthenticated)
				return unauthenticated();
			throw toHttpError(err);
		}
	}

	async function outbox(event: RequestEvent): Promise<Response> {
		const user = await sessionUser(event);
		if (user === null) return reply({ results: [] }, 401);

		let payload: unknown;
		try {
			payload = JSON.parse(await event.request.text());
		} catch {
			return reply({ error: 'bad_request' }, 400);
		}
		if (!isRecord(payload)) return reply({ error: 'bad_request' }, 400);
		if (payload.v !== 1) return reply({ error: 'reload_needed' }, 409);
		const entries = payload.entries;
		if (!Array.isArray(entries) || entries.length > MAX_ENTRIES || !entries.every(isUpload))
			return reply({ error: 'bad_request' }, 400);
		if (entries.some((e) => e.userId !== user)) return reply({ error: 'wrong_user' }, 409);

		const clients = api.forRequest(event);
		const results: EntryResult[] = [];
		let stopped = false;
		for (const entry of entries) {
			if (stopped) {
				results.push({ id: entry.id, result: 'not_attempted' });
				continue;
			}
			const refused = (name: string): EntryResult => ({
				id: entry.id,
				result: 'refused',
				refusal: { name }
			});
			const target = targets.get(entry.method);
			if (!target) {
				results.push(refused('not_replayable'));
				continue;
			}
			const createdAt = Date.parse(entry.createdAt);
			if (!KEY.test(entry.id) || Number.isNaN(createdAt)) {
				results.push(refused('malformed'));
				continue;
			}
			if (Date.now() - createdAt > MAX_AGE_MS) {
				results.push(refused('expired'));
				continue;
			}
			let request;
			try {
				request = fromJson(target.method.input, entry.body);
			} catch {
				results.push(refused('malformed'));
				continue;
			}
			let replayed = false;
			try {
				const call = clients.service(target.service) as unknown as Record<
					string,
					(req: unknown, opts: object) => Promise<unknown>
				>;
				const response = await call[target.method.localName](request, {
					headers: { 'Idempotency-Key': entry.id },
					onHeader: (h: Headers) => {
						replayed = h.get('x-replayed') === 'true';
					}
				});
				results.push({
					id: entry.id,
					result: replayed ? 'duplicate' : 'applied',
					response: toJson(target.method.output, response as never)
				});
			} catch (err) {
				const connectErr = ConnectError.from(err);
				const code = codeOf(connectErr);
				if (code === Code.Unauthenticated) return reply({ results }, 401);
				if (RETRY.has(code)) {
					const retryAfterSeconds = refusalOf(connectErr)?.retryAfterSeconds;
					results.push({
						id: entry.id,
						result: 'retry',
						...(retryAfterSeconds === undefined ? {} : { retryAfterSeconds })
					});
					stopped = true;
				} else if (SERVER_ERROR.has(code)) {
					results.push({ id: entry.id, result: 'server_error' });
					stopped = true;
				} else {
					const refusal = refusalOf(connectErr)!;
					results.push({
						id: entry.id,
						result: 'refused',
						refusal: {
							name: refusal.name,
							...(refusal.field === undefined ? {} : { field: refusal.field })
						}
					});
				}
			}
		}
		return reply({ results });
	}

	return { identity, outbox };
}

// The session's user id, or null without a session.
async function sessionUser(event: RequestEvent): Promise<string | null> {
	return (await event.locals.user)?.id ?? null;
}
