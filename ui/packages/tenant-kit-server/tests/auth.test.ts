import { Code } from '@connectrpc/connect';
import { isHttpError, type RequestEvent } from '@sveltejs/kit';
import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest';
import { PERSON_PARAM as UI_PARAM } from '../../tenant-kit-ui/src/lib/patterns/person-param.js';
import { SENTENCES } from '../../tenant-kit-ui/src/lib/sentences.js';
import { auth, createApiClient, sessionHandle } from '../src/index.js';
import { PERSON_PARAM } from '../src/person.js';
import { BROKEN, readsThen } from './lost-answer.js';
import {
	CLIENT_ADDRESS,
	DOWN_URL,
	EXPIRES_AT,
	INTERNAL_TOKEN,
	PASSWORD,
	OTHER_TOKEN,
	SESSION_TOKEN,
	USER,
	USERNAME,
	fakeEvent,
	startStubApi
} from './stub-api.js';

const COOKIE = '__Host-reports_session';
let stub: Awaited<ReturnType<typeof startStubApi>>;
let api: ReturnType<typeof createApiClient>;
const down = createApiClient({
	baseUrl: DOWN_URL,
	internalToken: INTERNAL_TOKEN,
	appName: 'reports'
});

beforeAll(async () => {
	stub = await startStubApi();
	api = createApiClient({
		baseUrl: stub.baseUrl,
		internalToken: INTERNAL_TOKEN,
		appName: 'reports'
	});
});
afterAll(() => stub.close());
beforeEach(() => {
	stub.state.fail = undefined;
	stub.state.whoAmI = undefined;
	stub.state.user = undefined;
});

const signedIn = () => fakeEvent({ cookies: { [COOKIE]: SESSION_TOKEN } });

describe('auth', () => {
	it('signIn sets the cookie and returns the user', async () => {
		const { event, calls } = fakeEvent();
		const user = await auth.signIn(event, api, { username: USERNAME, password: PASSWORD });
		expect(user.id).toBe(USER.id);
		expect(stub.state.seen.at(-1)!.body).toMatchObject({ clientAddress: CLIENT_ADDRESS });
		expect(stub.state.seen.at(-1)!.headers['x-session-token']).toBeUndefined();
		expect(calls).toEqual([
			{
				op: 'set',
				name: COOKIE,
				value: SESSION_TOKEN,
				opts: { path: '/', httpOnly: true, secure: true, sameSite: 'lax', expires: EXPIRES_AT }
			}
		]);
	});

	it('signIn sends the device label named from the User-Agent, never its text', async () => {
		const { event } = fakeEvent({
			headers: {
				'user-agent':
					'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36'
			}
		});
		await auth.signIn(event, api, { username: USERNAME, password: PASSWORD });
		expect(stub.state.seen.at(-1)!.body).toMatchObject({ deviceLabel: 'Chrome on Mac' });
	});

	it('a failed sign-in exposes a status and a fixed text only', async () => {
		const { event, calls } = fakeEvent();
		const wrong = await auth
			.signIn(event, api, { username: USERNAME, password: 'wrong' })
			.catch((e) => e);
		expect(isHttpError(wrong, 401)).toBe(true);
		expect(wrong.body.message).not.toContain('invalid username');

		stub.state.fail = Code.ResourceExhausted;
		const limited = await auth
			.signIn(event, api, { username: USERNAME, password: PASSWORD })
			.catch((e) => e);
		expect(isHttpError(limited, 429)).toBe(true);
		expect(limited.body.message).not.toContain('secret internal detail');
		expect(calls).toEqual([]);
	});

	it('signOut revokes the session and clears the cookie', async () => {
		const { event, jar } = signedIn();
		await auth.signOut(event, api);
		expect(stub.state.seen.at(-1)).toMatchObject({
			procedure: 'SignOut',
			body: { sessionToken: SESSION_TOKEN }
		});
		expect(jar.has(COOKIE)).toBe(false);
	});

	it('signOut forwards the client address and no session token', async () => {
		const { event } = signedIn();
		await auth.signOut(event, api);
		const seen = stub.state.seen.at(-1)!;
		expect(seen.procedure).toBe('SignOut');
		expect(seen.headers['x-client-address']).toEqual([CLIENT_ADDRESS]);
		expect(seen.headers['x-session-token']).toBeUndefined();
	});

	it('signOut clears the cookie even when the API is down', async () => {
		const { event, jar, calls } = signedIn();
		await auth.signOut(event, down);
		expect(jar.has(COOKIE)).toBe(false);
		expect(calls.map((c) => c.op)).toEqual(['delete']);
	});

	it('currentUser returns the user for a valid session', async () => {
		const user = await auth.currentUser(signedIn().event, api);
		expect(user?.username).toBe(USERNAME);
	});

	it('currentUser says whether the single sign-on provider knows the user', async () => {
		expect((await auth.currentUser(signedIn().event, api))?.ssoLinked).toBe(false);
		stub.state.user = { id: USER.id, username: USERNAME, ssoLinked: true };
		expect((await auth.currentUser(signedIn().event, api))?.ssoLinked).toBe(true);
	});

	it("currentUser re-sets the cookie to a sliding session's new expiry", async () => {
		const moved = new Date('2030-02-01T03:04:05Z');
		stub.state.whoAmI = { expiresAt: moved, sliding: true };
		const { event, calls } = signedIn();
		expect((await auth.currentUser(event, api))?.id).toBe(USER.id);
		expect(calls).toEqual([
			{
				op: 'set',
				name: COOKIE,
				value: SESSION_TOKEN,
				opts: { path: '/', httpOnly: true, secure: true, sameSite: 'lax', expires: moved }
			}
		]);
	});

	it("currentUser leaves a fixed session's cookie alone", async () => {
		stub.state.whoAmI = { expiresAt: EXPIRES_AT, sliding: false };
		const { event, calls } = signedIn();
		expect((await auth.currentUser(event, api))?.id).toBe(USER.id);
		expect(calls).toEqual([]);
	});

	it('currentUser clears the cookie on unauthenticated', async () => {
		const { event, jar } = fakeEvent({ cookies: { [COOKIE]: OTHER_TOKEN } });
		expect(await auth.currentUser(event, api)).toBeNull();
		expect(jar.has(COOKIE)).toBe(false);
	});

	it('currentUser keeps the cookie and throws 503 when the API is unavailable or too slow', async () => {
		for (const [client, fail] of [
			[down, undefined],
			[api, Code.Unavailable],
			[api, Code.DeadlineExceeded]
		] as const) {
			stub.state.fail = fail;
			const { event, jar } = signedIn();
			const err = await auth.currentUser(event, client).catch((e) => e);
			expect(isHttpError(err, 503)).toBe(true);
			expect(jar.get(COOKIE)).toBe(SESSION_TOKEN);
		}
	});

	it.each(Object.keys(BROKEN))(
		'currentUser throws 503 when its own answer is lost, since no action has run yet: %s',
		async (how) => {
			const { baseUrl } = await readsThen(BROKEN[how]);
			const client = createApiClient({
				baseUrl,
				internalToken: INTERNAL_TOKEN,
				appName: 'reports'
			});
			const { event, jar } = signedIn();
			const err = await auth.currentUser(event, client).catch((e) => e);
			expect(isHttpError(err, 503)).toBe(true);
			expect(jar.get(COOKIE)).toBe(SESSION_TOKEN);
		}
	);

	it('currentUser treats a malformed cookie as no session, asks nothing and clears it', async () => {
		for (const value of [
			`${SESSION_TOKEN}\r\nx`,
			`${SESSION_TOKEN.slice(1)}é`,
			`${SESSION_TOKEN.slice(1)} `
		]) {
			const before = stub.state.seen.length;
			const { event, jar } = fakeEvent({ cookies: { [COOKIE]: value } });
			expect(await auth.currentUser(event, api)).toBeNull();
			expect(stub.state.seen.length).toBe(before);
			expect(jar.has(COOKIE)).toBe(false);
		}
	});

	it('currentUser returns null without a cookie and asks nothing', async () => {
		const before = stub.state.seen.length;
		expect(await auth.currentUser(fakeEvent().event, api)).toBeNull();
		expect(stub.state.seen.length).toBe(before);
	});
});

describe('sessionHandle', () => {
	it('puts the user in locals, asking the API once and only when read', async () => {
		const { event } = signedIn();
		const before = stub.state.seen.length;
		const resolve = async (e: RequestEvent) => {
			expect(stub.state.seen.length).toBe(before);
			const [a, b] = await Promise.all([e.locals.user, e.locals.user]);
			expect(a?.id).toBe(USER.id);
			expect(b).toBe(a);
			return new Response('ok');
		};
		await sessionHandle(api)({ event, resolve });
		expect(stub.state.seen.length).toBe(before + 1);
	});
});

describe('the mark of the person a page was rendered for', () => {
	const post = async (query: string, cookies = { [COOKIE]: SESSION_TOKEN }) => {
		const { event } = fakeEvent({
			method: 'POST',
			url: `https://app.example.test/x${query}`,
			cookies
		});
		const ran: string[] = [];
		const resolve = async (e: RequestEvent) => {
			ran.push(e.url.href);
			return new Response('ok');
		};
		return { response: await sessionHandle(api)({ event, resolve }), ran };
	};
	const markOf = (id: string) => `${PERSON_PARAM}=${api.person.mark(id)}`;

	it("lets that person's action run, which does not see the mark", async () => {
		const { response, ran } = await post(`?/remove&q=1&${markOf(USER.id)}`);
		expect(await response.text()).toBe('ok');
		expect(ran).toEqual(['https://app.example.test/x?%2Fremove=&q=1']);
	});

	it("refuses another person's before the action runs, as an action's error in the words of tenant-kit-ui", async () => {
		for (const mark of [markOf('someone-else'), `${PERSON_PARAM}=`, `${PERSON_PARAM}=${USER.id}`]) {
			const { response, ran } = await post(`?/remove&${mark}`);
			expect(ran).toEqual([]);
			expect(response.status).toBe(409);
			expect(await response.json()).toEqual({
				type: 'error',
				error: { status: 409, message: SENTENCES.someoneElse }
			});
		}
	});

	it("is of the session's own user, whoever the app's handle puts in locals", async () => {
		const get = fakeEvent({
			url: 'https://app.example.test/x',
			cookies: { [COOKIE]: SESSION_TOKEN }
		});
		let mark: string | undefined;
		const resolve = async (e: RequestEvent) => {
			Object.defineProperty(e.locals, 'user', { value: Promise.resolve({ id: 'acting-as' }) });
			mark = await auth.personMark(e, api);
			return new Response('ok');
		};
		await sessionHandle(api)({ event: get.event, resolve });
		expect(api.person.is(mark!, USER.id)).toBe(true);
		expect((await post(`?/remove&${PERSON_PARAM}=${mark}`)).ran).toHaveLength(1);

		const nobody = fakeEvent({ url: 'https://app.example.test/login' });
		await sessionHandle(api)({ event: nobody.event, resolve });
		expect(mark).toBeUndefined();
		expect(await auth.personMark(fakeEvent({}).event, api)).toBeUndefined();
	});

	it('without a mark, and with nobody signed in, the request goes on as before', async () => {
		const before = stub.state.seen.length;
		expect((await post('?/remove')).ran).toEqual(['https://app.example.test/x?/remove']);
		expect(stub.state.seen.length).toBe(before);
		expect((await post(`?${markOf(USER.id)}`, {} as never)).ran).toEqual([
			'https://app.example.test/x'
		]);
	});

	it('says nothing outside the app: each is another one, and none holds the id', () => {
		const marks = [api.person.mark(USER.id), api.person.mark(USER.id)];
		expect(marks[0]).not.toBe(marks[1]);
		for (const mark of marks) {
			expect(mark).toMatch(/^[\w-]{38}$/);
			expect(Buffer.from(mark, 'base64url').includes(USER.id)).toBe(false);
			expect(api.person.is(mark, USER.id)).toBe(true);
		}
		const other = createApiClient({ baseUrl: DOWN_URL, internalToken: 'x', appName: 'reports' });
		expect(other.person.is(marks[0], USER.id)).toBe(false);
	});

	it('is sent under the name that tenant-kit-ui gives it', () => {
		expect(PERSON_PARAM).toBe(UI_PARAM);
	});
});
