import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { Code, ConnectError } from '@connectrpc/connect';
import type { RequestEvent } from '@sveltejs/kit';
import {
	BadRequestSchema,
	RetryInfoSchema,
	createApiClient,
	offlineRoutes,
	sessionHandle
} from '../src/index.js';
import { INTERNAL_TOKEN, SESSION_TOKEN, USER, fakeEvent, startStubApi } from './stub-api.js';
import { TestService } from './test-service.js';

type EntryBody = { result: string; refusal?: unknown };
type Body = { results: EntryBody[]; [key: string]: unknown };
const SAVE = '/testkit.v1.TestService/Save';
const PING = '/testkit.v1.TestService/Ping';
const DAY_MS = 86_400_000;

let stub: Awaited<ReturnType<typeof startStubApi>>;
beforeAll(async () => {
	stub = await startStubApi();
});
afterAll(() => stub.close());
beforeEach(() => {
	stub.state.saved.clear();
	stub.state.saveFail = undefined;
	stub.state.seen.length = 0;
});

const routesFor = (baseUrl: string, fetch?: typeof globalThis.fetch) =>
	offlineRoutes({
		api: createApiClient({ baseUrl, internalToken: INTERNAL_TOKEN, appName: 'reports', fetch }),
		services: [TestService],
		replay: [SAVE]
	});

const handleFor = (baseUrl: string) =>
	sessionHandle(createApiClient({ baseUrl, internalToken: INTERNAL_TOKEN, appName: 'reports' }));

const entry = (n: number, over: Record<string, unknown> = {}) => ({
	id: `entry-${n}`.padEnd(22, 'x'),
	userId: USER.id,
	method: SAVE,
	body: { text: `t${n}` },
	createdAt: new Date().toISOString(),
	...over
});

/** Posts `payload` (a string is sent as is) to the outbox route through sessionHandle, as a signed-in browser by default. */
async function post(
	payload: unknown,
	opts: { session?: boolean; baseUrl?: string; fetch?: typeof globalThis.fetch } = {}
) {
	const baseUrl = opts.baseUrl ?? stub.baseUrl;
	const { event } = fakeEvent({
		method: 'POST',
		cookies: opts.session === false ? {} : { '__Host-reports_session': SESSION_TOKEN },
		body: typeof payload === 'string' ? payload : JSON.stringify(payload)
	});
	const routes = routesFor(baseUrl, opts.fetch);
	const res = (await handleFor(baseUrl)({
		event,
		resolve: async () => routes.outbox(event as RequestEvent) as Promise<Response>
	})) as Response;
	return { status: res.status, body: (await res.json()) as Body };
}

const batch = (entries: unknown[]) => ({ v: 1, entries });
const saves = () => stub.state.seen.filter((s) => s.procedure === 'Save');
const results = (body: Body) => body.results.map((r: EntryBody) => r.result);

const refusal = (code: Code, name: string, field?: string, retrySeconds?: bigint) =>
	new ConnectError(name, code, undefined, [
		...(field ? [{ desc: BadRequestSchema, value: { fieldViolations: [{ field }] } }] : []),
		...(retrySeconds
			? [{ desc: RetryInfoSchema, value: { retryDelay: { seconds: retrySeconds } } }]
			: [])
	]);

describe('outbox route: the API answers', () => {
	it('a first success is applied with the response JSON', async () => {
		const { status, body } = await post(batch([entry(1)]));
		expect(status).toBe(200);
		expect(body.results).toEqual([
			{ id: entry(1).id, result: 'applied', response: { text: 'saved:t1' } }
		]);
	});

	it('a repeat is duplicate with the stored response', async () => {
		await post(batch([entry(1)]));
		const { body } = await post(batch([entry(1)]));
		expect(body.results).toEqual([
			{ id: entry(1).id, result: 'duplicate', response: { text: 'saved:t1' } }
		]);
	});

	it('the same batch posted twice is all duplicate and writes once', async () => {
		const entries = [entry(1), entry(2), entry(3)];
		const first = await post(batch(entries));
		expect(results(first.body)).toEqual(['applied', 'applied', 'applied']);
		const second = await post(batch(entries));
		expect(results(second.body)).toEqual(['duplicate', 'duplicate', 'duplicate']);
		expect(stub.state.saved.size).toBe(3);
	});

	it('sends the entry id as the Idempotency-Key, with the session and no forged header', async () => {
		await post(batch([entry(1)]));
		const seen = saves()[0];
		expect(seen.headers['idempotency-key']).toEqual([entry(1).id]);
		expect(seen.headers['x-session-token']).toEqual([SESSION_TOKEN]);
		expect(seen.headers['authorization']).toEqual([`Bearer ${INTERNAL_TOKEN}`]);
	});

	it('unauthenticated answers 401 with the results so far, and stops', async () => {
		stub.state.saveFail = (text) =>
			text === 't2' ? new ConnectError('no session', Code.Unauthenticated) : undefined;
		const { status, body } = await post(batch([entry(1), entry(2), entry(3)]));
		expect(status).toBe(401);
		expect(results(body)).toEqual(['applied']);
		expect(saves()).toHaveLength(2);
	});

	it.each([Code.Unavailable, Code.DeadlineExceeded, Code.Aborted, Code.ResourceExhausted])(
		'code %s is retry; later entries are not_attempted',
		async (code) => {
			stub.state.saveFail = (text) =>
				text === 't2' ? refusal(code, 'busy', undefined, 7n) : undefined;
			const { status, body } = await post(batch([entry(1), entry(2), entry(3)]));
			expect(status).toBe(200);
			expect(body.results).toEqual([
				{ id: entry(1).id, result: 'applied', response: { text: 'saved:t1' } },
				{ id: entry(2).id, result: 'retry', retryAfterSeconds: 7 },
				{ id: entry(3).id, result: 'not_attempted' }
			]);
			expect(saves()).toHaveLength(2);
		}
	);

	it('a retry without RetryInfo has no retryAfterSeconds', async () => {
		stub.state.saveFail = () => refusal(Code.Unavailable, 'busy');
		const { body } = await post(batch([entry(1)]));
		expect(body.results).toEqual([{ id: entry(1).id, result: 'retry' }]);
	});

	// Fails only the Save call, so the session lookup still works.
	const failing =
		(reason: unknown): typeof globalThis.fetch =>
		(input, init) =>
			String(input instanceof Request ? input.url : input).endsWith('/Save')
				? Promise.reject(reason)
				: globalThis.fetch(input, init);

	it('a network failure is retry', async () => {
		const { status, body } = await post(batch([entry(1), entry(2)]), {
			fetch: failing(new TypeError('fetch failed'))
		});
		expect(status).toBe(200);
		expect(results(body)).toEqual(['retry', 'not_attempted']);
	});

	it('a timeout is retry', async () => {
		const { body } = await post(batch([entry(1), entry(2)]), {
			fetch: failing(new ConnectError('the call timed out', Code.DeadlineExceeded))
		});
		expect(results(body)).toEqual(['retry', 'not_attempted']);
	});

	it('a call aborted on the way (canceled) is retry, not a refusal', async () => {
		const { body } = await post(batch([entry(1), entry(2)]), {
			fetch: failing(new DOMException('aborted', 'AbortError'))
		});
		expect(results(body)).toEqual(['retry', 'not_attempted']);
	});

	it.each([Code.Internal, Code.Unknown, Code.DataLoss, Code.Unimplemented])(
		'code %s is server_error; later entries are not_attempted',
		async (code) => {
			stub.state.saveFail = (text) =>
				text === 't1' ? refusal(code, 'secret internal detail') : undefined;
			const { body } = await post(batch([entry(1), entry(2)]));
			expect(body.results).toEqual([
				{ id: entry(1).id, result: 'server_error' },
				{ id: entry(2).id, result: 'not_attempted' }
			]);
			expect(JSON.stringify(body)).not.toContain('secret');
			expect(saves()).toHaveLength(1);
		}
	);

	it.each([
		Code.InvalidArgument,
		Code.NotFound,
		Code.PermissionDenied,
		Code.FailedPrecondition,
		Code.AlreadyExists
	])(
		'code %s is refused with the refusal name and field; the next entry is still called',
		async (code) => {
			stub.state.saveFail = (text) =>
				text === 't1' ? refusal(code, 'name_taken', 'text') : undefined;
			const { body } = await post(batch([entry(1), entry(2)]));
			expect(body.results).toEqual([
				{ id: entry(1).id, result: 'refused', refusal: { name: 'name_taken', field: 'text' } },
				{ id: entry(2).id, result: 'applied', response: { text: 'saved:t2' } }
			]);
		}
	);

	it('a refusal without a field has none', async () => {
		stub.state.saveFail = () => refusal(Code.NotFound, 'gone');
		const { body } = await post(batch([entry(1)]));
		expect(body.results).toEqual([
			{ id: entry(1).id, result: 'refused', refusal: { name: 'gone' } }
		]);
	});
});

describe('outbox route: the route decides', () => {
	it('another user in the batch is 409 wrong_user and calls nothing', async () => {
		const { status, body } = await post(batch([entry(1), entry(2, { userId: 'someone-else' })]));
		expect(status).toBe(409);
		expect(body).toEqual({ error: 'wrong_user' });
		expect(stub.state.seen.filter((s) => s.procedure === 'Save')).toHaveLength(0);
	});

	it('a method outside the replay list is refused: not_replayable, and not called', async () => {
		const { body } = await post(
			batch([entry(1, { method: PING }), entry(2, { method: '/nope.Svc/Nothing' }), entry(3)])
		);
		expect(body.results).toEqual([
			{ id: entry(1).id, result: 'refused', refusal: { name: 'not_replayable' } },
			{ id: entry(2).id, result: 'refused', refusal: { name: 'not_replayable' } },
			{ id: entry(3).id, result: 'applied', response: { text: 'saved:t3' } }
		]);
		expect(stub.state.seen.map((s) => s.procedure)).toEqual(['WhoAmI', 'Save']);
	});

	it('a createdAt 90 days old is refused: expired; 88 days is called; the future is called', async () => {
		const ago = (days: number) => new Date(Date.now() - days * DAY_MS).toISOString();
		const { body } = await post(
			batch([
				entry(1, { createdAt: ago(90) }),
				entry(2, { createdAt: ago(88) }),
				entry(3, { createdAt: new Date(Date.now() + DAY_MS).toISOString() })
			])
		);
		expect(body.results).toEqual([
			{ id: entry(1).id, result: 'refused', refusal: { name: 'expired' } },
			{ id: entry(2).id, result: 'applied', response: { text: 'saved:t2' } },
			{ id: entry(3).id, result: 'applied', response: { text: 'saved:t3' } }
		]);
		expect(saves()).toHaveLength(2);
	});

	it('a body that does not parse as the request is refused: malformed, and not called', async () => {
		const { status, body } = await post(
			batch([
				entry(1, { body: { text: 'ok', surprise: 1 } }),
				entry(2, { body: { text: 5 } }),
				entry(3, { body: 'a string' }),
				entry(4, { body: null }),
				entry(5, { createdAt: 'yesterday-ish' }),
				entry(6, { id: 'bad id\r\nx-evil: 1' }),
				entry(7)
			])
		);
		expect(status).toBe(200);
		expect(body.results.slice(0, 6).map((r: EntryBody) => [r.result, r.refusal])).toEqual(
			Array(6).fill(['refused', { name: 'malformed' }])
		);
		expect(body.results[6].result).toBe('applied');
		expect(saves()).toHaveLength(1);
	});

	it('an id that is not a key is refused: malformed', async () => {
		const { body } = await post(batch([entry(1, { id: 'short' })]));
		expect(body.results).toEqual([
			{ id: 'short', result: 'refused', refusal: { name: 'malformed' } }
		]);
		expect(saves()).toHaveLength(0);
	});
});

describe('outbox route: malformed uploads never answer 500', () => {
	it.each([
		['not JSON', '{nope'],
		['an empty body', ''],
		['JSON that is not an object', '[1,2]'],
		['no entries', JSON.stringify({ v: 1 })],
		['entries that is not a list', JSON.stringify({ v: 1, entries: 'x' })],
		['an entry that is not an object', JSON.stringify({ v: 1, entries: [1] })],
		[
			'an entry without a method',
			JSON.stringify({ v: 1, entries: [{ ...entry(1), method: undefined }] })
		],
		['51 entries', JSON.stringify(batch(Array.from({ length: 51 }, (_, i) => entry(i))))]
	])('%s is 400', async (_name, payload) => {
		const { status } = await post(payload);
		expect(status).toBe(400);
		expect(saves()).toHaveLength(0);
	});

	it('exactly 50 entries is accepted', async () => {
		const { status, body } = await post(batch(Array.from({ length: 50 }, (_, i) => entry(i))));
		expect(status).toBe(200);
		expect(body.results).toHaveLength(50);
	});

	it.each([[2], [0], ['1'], [undefined]])('v %s is 409 reload_needed', async (v) => {
		const { status, body } = await post({ v, entries: [entry(1)] });
		expect(status).toBe(409);
		expect(body).toEqual({ error: 'reload_needed' });
		expect(saves()).toHaveLength(0);
	});

	it('no session at all is 401 with no results, and the API is not asked', async () => {
		const { status, body } = await post(batch([entry(1)]), { session: false });
		expect(status).toBe(401);
		expect(body).toEqual({ results: [] });
		expect(stub.state.seen).toHaveLength(0);
	});

	it('a session the API no longer knows is 401', async () => {
		const { event } = fakeEvent({
			method: 'POST',
			cookies: { '__Host-reports_session': 'R'.repeat(42) + 'A' },
			body: JSON.stringify(batch([entry(1)]))
		});
		const routes = routesFor(stub.baseUrl);
		const res = (await handleFor(stub.baseUrl)({
			event,
			resolve: async () => routes.outbox(event as RequestEvent) as Promise<Response>
		})) as Response;
		expect(res.status).toBe(401);
		expect(saves()).toHaveLength(0);
	});
});

describe('identity route', () => {
	const identity = async (session: boolean) => {
		const { event } = fakeEvent({
			cookies: session ? { '__Host-reports_session': SESSION_TOKEN } : {}
		});
		const routes = routesFor(stub.baseUrl);
		const res = (await handleFor(stub.baseUrl)({
			event,
			resolve: async () => routes.identity(event as RequestEvent) as Promise<Response>
		})) as Response;
		return { status: res.status, body: (await res.json()) as Record<string, unknown> };
	};

	it('is 401 without a session', async () => {
		expect((await identity(false)).status).toBe(401);
		expect(stub.state.seen).toHaveLength(0);
	});

	it('answers the user, the permissions and the session expiry', async () => {
		stub.state.whoAmI = { expiresAt: new Date('2030-01-02T03:04:05Z'), sliding: true };
		const { status, body } = await identity(true);
		stub.state.whoAmI = undefined;
		expect(status).toBe(200);
		expect(stub.state.seen.map((s) => s.procedure)).toEqual(['WhoAmI']);
		expect(body).toEqual({
			userId: USER.id,
			username: USER.username,
			permissions: [],
			sessionExpiresAt: '2030-01-02T03:04:05.000Z',
			sliding: true
		});
	});

	it('has a null expiry when the API sends none', async () => {
		const { body } = await identity(true);
		expect(body.sessionExpiresAt).toBeNull();
		expect(body.sliding).toBe(false);
	});
});
