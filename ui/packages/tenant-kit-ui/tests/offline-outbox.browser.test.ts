import { create, createFileRegistry, type JsonValue, type Message } from '@bufbuild/protobuf';
import type { GenMessage } from '@bufbuild/protobuf/codegenv2';
import {
	FieldDescriptorProto_Label,
	FieldDescriptorProto_Type,
	FileDescriptorProtoSchema
} from '@bufbuild/protobuf/wkt';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { acknowledge, updateEntry } from '../src/lib/offline/entries';
import { kitDatabaseName } from '../src/lib/offline/identity';
import { internals } from '../src/lib/offline/store';
import {
	createOutbox,
	openStore,
	readIdentity,
	writeIdentity,
	type Entry,
	type Identity,
	type Outbox,
	type OutboxStatus,
	type Store
} from '../src/lib/offline';

const registry = createFileRegistry(
	create(FileDescriptorProtoSchema, {
		name: 'offline/v1/outbox.proto',
		package: 'offline.v1',
		syntax: 'proto3',
		messageType: [
			{
				name: 'Note',
				field: [
					{
						name: 'text',
						number: 1,
						label: FieldDescriptorProto_Label.OPTIONAL,
						type: FieldDescriptorProto_Type.STRING,
						jsonName: 'text'
					}
				]
			}
		]
	}),
	() => undefined
);
type Note = Message<'offline.v1.Note'> & { text: string };
const NoteSchema = registry.getMessage('offline.v1.Note') as unknown as GenMessage<Note>;
const save = { procedure: '/offline.v1.NoteService/Save', input: NoteSchema };
const note = (text: string) => create(NoteSchema, { text });

let counter = 0;
const freshApp = () => `outbox${Date.now()}-${counter++}`;

type Upload = { id: string; userId: string; method: string; body: JsonValue; createdAt: string };
type Result = {
	id: string;
	result: string;
	response?: JsonValue;
	refusal?: { name: string; field?: string };
	retryAfterSeconds?: number;
};
type Reply = Response | 'throw';
type Responder = (entries: Upload[]) => Reply | Promise<Reply>;

const json = (status: number, data: unknown) =>
	new Response(JSON.stringify(data), { status, headers: { 'content-type': 'application/json' } });

/** Answers every entry with `first`, and `rest` after it (default `not_attempted`). */
const answer =
	(first: (e: Upload, i: number) => Omit<Result, 'id'> | undefined): Responder =>
	(entries) => {
		const results: Result[] = [];
		let stopped = false;
		for (const [i, e] of entries.entries()) {
			const r = stopped ? { result: 'not_attempted' } : (first(e, i) ?? { result: 'applied' });
			if (r.result === 'retry' || r.result === 'server_error') stopped = true;
			results.push({ id: e.id, ...r });
		}
		return json(200, { results });
	};
const applyAll = answer(() => ({ result: 'applied', response: { ok: true } }));
const all = (result: string, extra: Omit<Result, 'id' | 'result'> = {}) =>
	answer(() => ({ result, ...extra }));

const IDENTITY = {
	userId: 'u1',
	username: 'ana',
	permissions: [],
	sessionExpiresAt: null,
	sliding: true
};

/** A scripted server: outbox answers are taken in order from `next`, then from `otherwise`. */
function server() {
	const posts: { body: string; entries: Upload[] }[] = [];
	const next: Responder[] = [];
	const identity: (Reply | Promise<Reply>)[] = [];
	let otherwise: Responder = applyAll;
	const fetch = vi.fn(async (url: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
		let reply: Reply;
		if (String(url) === '/offline/identity')
			reply = await (identity.shift() ?? json(200, IDENTITY));
		else {
			const body = init!.body as string;
			const entries = (JSON.parse(body) as { entries: Upload[] }).entries;
			posts.push({ body, entries });
			reply = await (next.shift() ?? otherwise)(entries);
		}
		if (reply === 'throw') throw new TypeError('Failed to fetch');
		return reply;
	});
	return {
		fetch: fetch as unknown as typeof globalThis.fetch,
		posts,
		next,
		identity,
		set otherwise(r: Responder) {
			otherwise = r;
		}
	};
}

/** Injected time: timers run only when the test advances the clock; their promises are awaited. */
function clock(start = 1_800_000_000_000) {
	let t = start;
	let seq = 0;
	const timers = new Map<number, { at: number; ms: number; fn: () => unknown }>();
	return {
		now: () => t,
		timers: {
			setTimeout: (fn: () => void, ms: number) => {
				timers.set(++seq, { at: t + ms, ms, fn });
				return seq;
			},
			clearTimeout: (h: unknown) => void timers.delete(h as number)
		},
		pending: () => [...timers.values()].sort((a, b) => a.at - b.at).map((x) => x.ms),
		async advance(ms: number) {
			const end = t + ms;
			for (;;) {
				const due = [...timers.entries()]
					.filter(([, x]) => x.at <= end)
					.sort((a, b) => a[1].at - b[1].at)[0];
				if (!due) break;
				timers.delete(due[0]);
				t = due[1].at;
				await due[1].fn();
			}
			t = end;
		}
	};
}

const opened: { stores: Store[]; outboxes: Outbox[]; apps: string[] } = {
	stores: [],
	outboxes: [],
	apps: []
};
afterEach(async () => {
	vi.unstubAllGlobals();
	for (const o of opened.outboxes.splice(0)) o.stop();
	for (const s of opened.stores.splice(0)) await s.destroy().catch(() => undefined);
	for (const app of opened.apps.splice(0)) indexedDB.deleteDatabase(kitDatabaseName(app));
});

async function setup(
	opts: { random?: () => number; app?: string; store?: Store; start?: boolean } = {}
) {
	const app = opts.app ?? freshApp();
	opened.apps.push(app);
	const store =
		opts.store ??
		(await openStore({
			app,
			userId: 'u1',
			version: 1,
			collections: { notes: { keyPath: 'id' } }
		}));
	if (!opts.store) opened.stores.push(store);
	const srv = server();
	const time = clock();
	const outbox = createOutbox({
		app,
		store,
		fetch: srv.fetch,
		now: time.now,
		random: opts.random ?? (() => 0),
		timers: time.timers
	});
	opened.outboxes.push(outbox);
	const status: OutboxStatus[] = [];
	outbox.status.subscribe((s) => status.push(s));
	const current = () => status[status.length - 1];
	if (opts.start) outbox.start();
	return { app, store, srv, time, outbox, status, current };
}

const add = (store: Store, ...texts: string[]) =>
	store.write((tx) => texts.map((t) => tx.enqueue(save, note(t))));
const texts = (entries: { body: JsonValue }[]) =>
	entries.map((e) => (e.body as { text: string }).text);

describe('acknowledgement', () => {
	it('applies results in sequence order and runs onApplied in the transaction that deletes the entry', async () => {
		const { store, srv, outbox, current } = await setup();
		// Later writes get earlier timestamps: the order is the sequence, never createdAt.
		let stamp = 9;
		vi.spyOn(Date.prototype, 'toISOString').mockImplementation(
			() => `2026-12-16T00:00:0${stamp--}.000Z`
		);
		await add(store, 'a');
		await add(store, 'b', 'c');
		vi.restoreAllMocks();
		srv.otherwise = answer((e, i) => ({
			result: i === 1 ? 'duplicate' : 'applied',
			response: { n: i }
		}));
		const seen: { text: string; response: JsonValue }[] = [];
		outbox.onApplied(save.procedure, (tx, entry: Entry, response) => {
			seen.push({ text: (entry.body as { text: string }).text, response });
			tx.put('notes', { id: entry.id, response });
		});

		await outbox.kick();

		expect(texts(srv.posts[0].entries)).toEqual(['a', 'b', 'c']);
		expect(seen).toEqual([
			{ text: 'a', response: { n: 0 } },
			{ text: 'b', response: { n: 1 } },
			{ text: 'c', response: { n: 2 } }
		]);
		expect(await store.entries()).toEqual([]);
		expect(await store.list('notes')).toHaveLength(3);
		expect(current()).toMatchObject({ state: 'idle', waiting: 0 });
	});

	it('keeps the entry and drops the handler’s changes when the handler throws, and sends nothing after it', async () => {
		const { store, srv, outbox, current } = await setup();
		await add(store, 'a', 'b', 'c');
		outbox.onApplied(save.procedure, (tx, entry) => {
			tx.put('notes', { id: entry.id });
			if ((entry.body as { text: string }).text === 'b') throw new Error('handler');
		});
		const error = vi.spyOn(console, 'error').mockImplementation(() => undefined);

		await outbox.kick();

		expect(texts(await store.entries())).toEqual(['b', 'c']);
		expect(await store.list('notes')).toHaveLength(1);
		expect(srv.posts).toHaveLength(1);
		expect(current().state).toBe('backing_off');
		expect((await store.entries())[0]).toMatchObject({ serverErrors: 1, state: 'waiting' });
		expect(error).toHaveBeenCalledOnce();
		expect(error).toHaveBeenCalledWith(expect.stringContaining(save.procedure), expect.any(Error));
	});
});

describe('results', () => {
	it('stops a batch at retry and resends from that entry', async () => {
		const { store, srv, time, outbox, current } = await setup({ start: true });
		await vi.waitFor(() => expect(current()).toBeDefined());
		srv.next.push(answer((_, i) => (i === 1 ? { result: 'retry' } : undefined)));
		await add(store, 'a', 'b', 'c');
		await outbox.kick();

		expect(texts(await store.entries())).toEqual(['b', 'c']);
		expect((await store.entries())[0]).toMatchObject({ attempts: 1, serverErrors: 0 });
		expect(current()).toMatchObject({ state: 'backing_off', waiting: 2 });

		await time.advance(2_000);
		expect(texts(srv.posts.at(-1)!.entries)).toEqual(['b', 'c']);
		expect(await store.entries()).toEqual([]);
		expect(current().state).toBe('idle');
	});

	it('backs off 2, 4, 8 … seconds capped at 300, and a success resets it', async () => {
		const { store, srv, time, outbox } = await setup({ start: true });
		srv.otherwise = all('retry');
		await add(store, 'a');
		await outbox.kick();
		const delays: number[] = [];
		for (let i = 0; i < 10; i++) {
			const pending = time.pending();
			expect(pending).toHaveLength(1);
			delays.push(pending[0]);
			await time.advance(pending[0]);
		}
		expect(delays).toEqual([
			2_000, 4_000, 8_000, 16_000, 32_000, 64_000, 128_000, 256_000, 300_000, 300_000
		]);

		srv.next.push(applyAll);
		await time.advance(time.pending()[0]);
		expect(await store.entries()).toEqual([]);
		expect(time.pending()).toEqual([]);

		await add(store, 'b');
		await outbox.kick();
		expect(time.pending()).toEqual([2_000]);
	});

	it('waits for retryAfterSeconds when it is longer than the backoff, whatever the jitter', async () => {
		const { store, srv, time, outbox } = await setup({ start: true, random: () => 0.999 });
		srv.otherwise = all('retry');
		await add(store, 'a');
		srv.next.push(all('retry', { retryAfterSeconds: 30 }));
		await outbox.kick();
		expect(time.pending()).toEqual([30_000]);

		await time.advance(30_000);
		// Jitter only ever shortens a backoff, never below its 80 %.
		const [jittered] = time.pending();
		expect(jittered).toBeLessThanOrEqual(4_000);
		expect(jittered).toBeGreaterThanOrEqual(3_200);
	});

	it('marks an entry stuck after five server_error in a row and sends nothing until retryStuck', async () => {
		const { store, srv, time, outbox, current } = await setup({ start: true });
		srv.otherwise = all('server_error');
		const [id] = await add(store, 'a');
		await add(store, 'b');
		await outbox.kick();
		for (let i = 0; i < 4; i++) await time.advance(time.pending()[0]);

		expect(srv.posts).toHaveLength(5);
		expect((await store.entries())[0]).toMatchObject({ id, state: 'stuck', serverErrors: 5 });
		expect(current()).toMatchObject({ state: 'blocked', stuck: 1, waiting: 1 });
		expect(time.pending()).toEqual([]);

		await outbox.kick();
		window.dispatchEvent(new Event('online'));
		await time.advance(600_000);
		expect(srv.posts).toHaveLength(5);

		srv.otherwise = applyAll;
		await outbox.retryStuck(id);
		await vi.waitFor(() => expect(current()).toMatchObject({ state: 'idle', stuck: 0 }));
		expect(texts(srv.posts.at(-1)!.entries)).toEqual(['a', 'b']);
		expect(await store.entries()).toEqual([]);
	});

	it('resets serverErrors to 0 on any other result', async () => {
		const { store, srv, time, outbox } = await setup({ start: true });
		srv.otherwise = all('server_error');
		await add(store, 'a');
		await outbox.kick();
		for (let i = 0; i < 3; i++) await time.advance(time.pending()[0]);
		expect((await store.entries())[0]).toMatchObject({ serverErrors: 4, state: 'waiting' });

		srv.next.push(all('retry'));
		await time.advance(time.pending()[0]);
		expect((await store.entries())[0]).toMatchObject({ serverErrors: 0, attempts: 1 });
	});

	it('marks a refused entry, keeps it, and does not let it block the next', async () => {
		const { store, srv, outbox, current } = await setup();
		await add(store, 'a', 'b');
		srv.next.push(
			answer((_, i) =>
				i === 0 ? { result: 'refused', refusal: { name: 'too_late', field: 'when' } } : undefined
			)
		);
		await outbox.kick();

		const [kept] = await store.entries();
		expect(kept).toMatchObject({
			state: 'refused',
			refusal: { name: 'too_late', field: 'when' },
			body: { text: 'a' }
		});
		expect(current()).toMatchObject({ state: 'idle', refused: 1, waiting: 0 });

		await add(store, 'c');
		await outbox.kick();
		expect(texts(srv.posts[1].entries)).toEqual(['c']);
	});

	it('never builds a batch over 50 entries or 56 000 bytes', async () => {
		const { store, srv, outbox } = await setup();
		await add(store, ...Array.from({ length: 120 }, (_, i) => `n${i}`));
		await add(store, ...Array.from({ length: 5 }, (_, i) => `${i}`.repeat(20_000)));
		await outbox.kick();

		expect(srv.posts.map((p) => p.entries.length)).toEqual([50, 50, 22, 2, 1]);
		for (const p of srv.posts) {
			expect(new TextEncoder().encode(p.body).length).toBeLessThanOrEqual(56_000);
			expect(JSON.parse(p.body)).toMatchObject({ v: 1 });
		}
		expect(srv.posts.flatMap((p) => texts(p.entries)).slice(0, 3)).toEqual(['n0', 'n1', 'n2']);
		expect(await store.entries()).toEqual([]);
	});
});

describe('transport', () => {
	it('goes offline when fetch throws with navigator.onLine false, leaving serverErrors alone', async () => {
		const { store, srv, outbox, current } = await setup({ start: true });
		await add(store, 'a');
		srv.next.push(all('server_error'));
		await outbox.kick();
		expect((await store.entries())[0].serverErrors).toBe(1);

		vi.spyOn(Navigator.prototype, 'onLine', 'get').mockReturnValue(false);
		srv.next.push(() => 'throw');
		await outbox.kick();
		expect(current().state).toBe('offline');
		expect((await store.entries())[0]).toMatchObject({ serverErrors: 1, attempts: 0 });

		vi.restoreAllMocks();
		window.dispatchEvent(new Event('online'));
		await vi.waitFor(() => expect(current()).toMatchObject({ state: 'idle', waiting: 0 }));
	});

	it('backs off on a thrown fetch while online, a 5xx, a body that is not JSON or does not match', async () => {
		const { store, srv, time, outbox, current } = await setup({ start: true });
		await add(store, 'a', 'b');
		srv.next.push(
			() => 'throw',
			() => json(503, { error: 'down' }),
			() => new Response('<html>', { status: 200 }),
			(entries) => json(200, { results: [{ id: entries[1].id, result: 'applied' }] }),
			() => json(200, { results: 'nope' })
		);
		await outbox.kick();
		for (let i = 0; i < 4; i++) {
			expect(current().state).toBe('backing_off');
			await time.advance(time.pending()[0]);
		}
		expect(srv.posts).toHaveLength(5);
		expect(await store.entries()).toMatchObject([
			{ serverErrors: 0, attempts: 0, state: 'waiting' },
			{ serverErrors: 0, attempts: 0, state: 'waiting' }
		]);
		expect(time.pending()).toEqual([32_000]);
	});

	it('counts a 400 as a server_error of the batch’s head only', async () => {
		const { store, srv, outbox, current } = await setup({ start: true });
		await add(store, 'a', 'b');
		srv.next.push(() => json(400, { error: 'bad_request' }));
		await outbox.kick();
		expect(await store.entries()).toMatchObject([
			{ serverErrors: 1, body: { text: 'a' } },
			{ serverErrors: 0, body: { text: 'b' } }
		]);
		expect(current().state).toBe('backing_off');
	});

	it('sets reloadNeeded on 409 reload_needed and backs off', async () => {
		const { store, srv, time, outbox, current } = await setup({ start: true });
		await add(store, 'a');
		srv.next.push(() => json(409, { error: 'reload_needed' }));
		await outbox.kick();
		expect(current()).toMatchObject({ state: 'backing_off', reloadNeeded: true, waiting: 1 });
		expect(time.pending()).toEqual([2_000]);
	});
});

describe('sign-in', () => {
	it('applies the results of a 401, then waits in sign_in until the same user is back', async () => {
		const { store, srv, time, outbox, current } = await setup({ start: true });
		await add(store, 'a', 'b');
		srv.next.push((entries) =>
			json(401, { results: [{ id: entries[0].id, result: 'applied', response: {} }] })
		);
		await outbox.kick();
		expect(texts(await store.entries())).toEqual(['b']);
		expect(current().state).toBe('sign_in');

		await outbox.kick();
		window.dispatchEvent(new Event('online'));
		await time.advance(600_000);
		expect(srv.posts).toHaveLength(1);

		srv.identity.push(json(200, { ...IDENTITY, userId: 'u2', username: 'bo' }));
		expect(await outbox.refreshIdentity()).toMatchObject({ userId: 'u2' });
		await outbox.kick();
		expect(current().state).toBe('sign_in');
		expect(srv.posts).toHaveLength(1);

		srv.identity.push(json(200, IDENTITY));
		expect(await outbox.refreshIdentity()).toMatchObject({ userId: 'u1', username: 'ana' });
		await vi.waitFor(() => expect(current()).toMatchObject({ state: 'idle', waiting: 0 }));
		expect(srv.posts).toHaveLength(2);
	});

	it('stops in sign_in on 409 wrong_user and sends nothing more', async () => {
		const { store, srv, time, outbox, current } = await setup({ start: true });
		await add(store, 'a');
		srv.next.push(() => json(409, { error: 'wrong_user' }));
		await outbox.kick();
		expect(current().state).toBe('sign_in');
		await add(store, 'b');
		await outbox.kick();
		window.dispatchEvent(new Event('online'));
		document.dispatchEvent(new Event('visibilitychange'));
		await time.advance(600_000);
		expect(srv.fetch).toHaveBeenCalledTimes(1);
		expect(await store.entries()).toHaveLength(2);
	});

	it('refreshIdentity: 200 writes, 401 moves to sign_in keeping everything, anything else changes nothing', async () => {
		const { app, store, srv, outbox, current } = await setup();
		const cached: Identity = {
			...IDENTITY,
			permissions: ['x'],
			fetchedAt: '2026-12-01T00:00:00.000Z'
		};
		await writeIdentity(app, cached);
		await add(store, 'a');

		srv.identity.push(json(503, { error: 'unavailable' }), 'throw', new Response('x'));
		for (let i = 0; i < 3; i++) expect(await outbox.refreshIdentity()).toBeUndefined();
		expect(await readIdentity(app)).toEqual(cached);
		expect(current().state).toBe('idle');

		srv.identity.push(json(401, { error: 'unauthenticated' }));
		expect(await outbox.refreshIdentity()).toBeUndefined();
		expect(current().state).toBe('sign_in');
		expect(await readIdentity(app)).toEqual(cached);
		expect(await store.entries()).toHaveLength(1);

		srv.identity.push(json(200, IDENTITY));
		const fresh = await outbox.refreshIdentity();
		expect(fresh).toEqual({ ...IDENTITY, fetchedAt: new Date(1_800_000_000_000).toISOString() });
		expect(await readIdentity(app)).toEqual(fresh);
	});
});

describe('triggers and tabs', () => {
	it('drains after an enqueue without a kick', async () => {
		const { store, srv, current } = await setup({ start: true });
		await vi.waitFor(() => expect(current()).toBeDefined());
		await add(store, 'a');
		await vi.waitFor(() => expect(srv.posts).toHaveLength(1));
		await vi.waitFor(() => expect(current()).toMatchObject({ state: 'idle', waiting: 0 }));
	});

	it('polls the store every 2 s without BroadcastChannel', async () => {
		vi.stubGlobal('BroadcastChannel', undefined);
		const { store, srv, time, current } = await setup({ start: true });
		await vi.waitFor(() => expect(current()).toBeDefined());
		await add(store, 'a');
		expect(srv.posts).toHaveLength(0);
		await time.advance(2_000);
		await vi.waitFor(() => expect(srv.posts).toHaveLength(1));
	});

	describe.each([
		['navigator.locks', false],
		['the lease row', true]
	])('election with %s', (_, withoutLocks) => {
		it('lets one of two tabs send, and the other take over within 30 s of it stopping', async () => {
			if (withoutLocks) vi.spyOn(Navigator.prototype, 'locks', 'get').mockReturnValue(undefined!);
			const a = await setup({ start: true });
			const b = await setup({ start: true, app: a.app, store: a.store });
			await vi.waitFor(() => expect(b.current()).toBeDefined());
			await add(a.store, 'one');
			await vi.waitFor(() => expect(a.srv.posts.length + b.srv.posts.length).toBe(1));
			await vi.waitFor(async () => expect(await a.store.entries()).toEqual([]));
			const [leader, follower] = a.srv.posts.length === 1 ? [a, b] : [b, a];
			await follower.outbox.kick();
			await follower.time.advance(20_000);
			expect(follower.srv.posts).toHaveLength(0);

			leader.outbox.stop();
			await add(a.store, 'two');
			await follower.time.advance(30_000);
			await vi.waitFor(() => expect(follower.srv.posts).toHaveLength(1));
			expect(texts(follower.srv.posts[0].entries)).toEqual(['two']);
			expect(leader.srv.posts).toHaveLength(1);
		});
	});

	it('takes over a lease row left by a vanished tab only once it expires', async () => {
		vi.spyOn(Navigator.prototype, 'locks', 'get').mockReturnValue(undefined!);
		const app = freshApp();
		const t = clock().now();
		await new Promise<void>((resolve, reject) => {
			const open = indexedDB.open(kitDatabaseName(app), 1);
			open.onupgradeneeded = () => {
				for (const s of ['identity', 'lease', 'meta']) open.result.createObjectStore(s);
			};
			open.onsuccess = () => {
				const tx = open.result.transaction('lease', 'readwrite');
				tx.objectStore('lease').put({ owner: 'gone', expiresAt: t + 30_000 }, 'drain');
				tx.oncomplete = () => (open.result.close(), resolve());
				tx.onerror = () => reject(tx.error);
			};
		});
		const { store, srv, time, outbox } = await setup({ app, start: true });
		await add(store, 'a');
		await outbox.kick();
		await time.advance(29_999);
		expect(srv.posts).toHaveLength(0);
		await time.advance(1);
		await vi.waitFor(() => expect(srv.posts).toHaveLength(1));
	});
});

describe('lifecycle and status', () => {
	it('reports counts and persistence, and start is idempotent', async () => {
		const { store, srv, outbox, current } = await setup();
		srv.otherwise = answer((_, i) =>
			i === 0 ? { result: 'refused', refusal: { name: 'nope' } } : { result: 'server_error' }
		);
		await add(store, 'a', 'b', 'c');
		outbox.start();
		outbox.start();
		await vi.waitFor(() =>
			expect(current()).toMatchObject({
				state: 'backing_off',
				waiting: 2,
				refused: 1,
				stuck: 0,
				reloadNeeded: false
			})
		);
		expect(srv.posts).toHaveLength(1);
		expect([true, false, null]).toContain(current().persisted);
	});

	it('stop removes every listener, timer and channel start created', async () => {
		const targets = [window, document] as EventTarget[];
		const added = targets.map((t) => vi.spyOn(t, 'addEventListener'));
		const removed = targets.map((t) => vi.spyOn(t, 'removeEventListener'));
		const channels: BroadcastChannel[] = [];
		const Real = BroadcastChannel;
		vi.stubGlobal(
			'BroadcastChannel',
			class extends Real {
				constructor(name: string) {
					super(name);
					channels.push(this);
				}
			}
		);
		const { store, srv, time, outbox } = await setup();
		srv.otherwise = all('retry');
		await add(store, 'a');
		const before = channels.length;
		outbox.start();
		await outbox.kick();
		expect(time.pending()).toHaveLength(1);
		const mine = channels.slice(before);
		const close = mine.map((c) => vi.spyOn(c, 'close'));
		const calls = (spies: typeof added) =>
			spies.flatMap((spy, i) => spy.mock.calls.map(([type, fn]) => [i, type, fn]));
		const listeners = calls(added);

		outbox.stop();
		outbox.stop();

		expect(time.pending()).toEqual([]);
		expect(listeners.length).toBeGreaterThanOrEqual(2);
		for (const l of listeners) expect(calls(removed)).toContainEqual(l);
		expect(mine.length).toBeGreaterThanOrEqual(1);
		await vi.waitFor(() => close.forEach((c) => expect(c).toHaveBeenCalled()));
		expect(mine.every((c) => c.onmessage === null)).toBe(true);
	});

	it('releases the drain lock on stop, after a bare kick and when a batch is in flight', async () => {
		const held = async (app: string) =>
			((await navigator.locks.query()).held ?? []).some((l) => l.name === `tk:${app}:drain`);

		const bare = await setup();
		await add(bare.store, 'a');
		await bare.outbox.kick();
		expect(await held(bare.app)).toBe(true);
		bare.outbox.stop();
		await vi.waitFor(async () => expect(await held(bare.app)).toBe(false));

		const busy = await setup({ start: true });
		let answer!: () => void;
		const gate = new Promise<void>((r) => (answer = r));
		const fetchSpy = vi.mocked(busy.srv.fetch);
		fetchSpy.mockImplementationOnce(async (_url, init) => {
			await gate;
			return applyAll(JSON.parse(init!.body as string).entries) as Response;
		});
		await add(busy.store, 'a', 'b');
		const kicked = busy.outbox.kick();
		await vi.waitFor(() => expect(fetchSpy).toHaveBeenCalled());
		busy.outbox.stop();
		answer();
		await kicked;
		await vi.waitFor(async () => expect(await held(busy.app)).toBe(false));
		expect(await busy.store.entries()).toEqual([]);
	});

	it('backs off without spinning when the store connection is closed', async () => {
		const { store, srv, time, outbox, current } = await setup({ start: true });
		await vi.waitFor(() => expect(current()).toBeDefined());
		internals(store).db.close();
		await outbox.kick();
		await outbox.kick();
		expect(current().state).toBe('backing_off');
		expect(time.pending()).toHaveLength(1);
		expect(srv.posts).toHaveLength(0);
	});
});

const lockHeld = async (app: string) =>
	((await navigator.locks.query()).held ?? []).some((l) => l.name === `tk:${app}:drain`);

/** An outbox answer held until `open()`. */
function gated() {
	let open!: () => void;
	const opened = new Promise<void>((r) => (open = r));
	const responder: Responder = async (entries) => {
		await opened;
		return applyAll(entries);
	};
	return { responder, open };
}

const never = () => new Promise<never>(() => undefined);

describe('wakeups and stop', () => {
	it('drains again for a wakeup during the last count of a drain', async () => {
		vi.stubGlobal('BroadcastChannel', undefined);
		const { store, srv, outbox, current } = await setup();
		const real = store.entries.bind(store);
		let injected = false;
		vi.spyOn(store, 'entries').mockImplementation(async (filter) => {
			const found = await real(filter);
			if (!injected && srv.posts.length === 1 && current().state === 'idle') {
				injected = true;
				await add(store, 'b');
				void outbox.kick();
			}
			return found;
		});
		await add(store, 'a');
		await outbox.kick();
		await vi.waitFor(() => expect(srv.posts).toHaveLength(2));
		expect(injected).toBe(true);
		expect(texts(srv.posts[1].entries)).toEqual(['b']);
	});

	it('drains again for an enqueue heard while the last queue read of a pass is pending', async () => {
		const channels: BroadcastChannel[] = [];
		const Real = BroadcastChannel;
		vi.stubGlobal(
			'BroadcastChannel',
			class extends Real {
				constructor(name: string) {
					super(name);
					channels.push(this);
				}
			}
		);
		const { store, srv, outbox, current } = await setup();
		outbox.start();
		// The outbox's own channel: a listener added now runs right after its onmessage.
		const own = channels[channels.length - 1];
		await outbox.kick();
		expect(current().state).toBe('idle');
		const real = store.entries.bind(store);
		let reads = 0;
		vi.spyOn(store, 'entries').mockImplementation(async (filter) => {
			const found = await real(filter);
			if (srv.posts.length === 1 && current().state === 'draining' && ++reads === 2) {
				const heard = new Promise((r) => own.addEventListener('message', r, { once: true }));
				await add(store, 'b');
				await heard;
			}
			return found;
		});
		await add(store, 'a');
		await vi.waitFor(() => expect(srv.posts).toHaveLength(2));
		expect(texts(srv.posts[1].entries)).toEqual(['b']);
	});

	it('does not take the lock again when stop comes during a queue read with a kick pending', async () => {
		const a = await setup();
		let release!: () => void;
		const gate = new Promise<void>((r) => (release = r));
		const real = a.store.entries.bind(a.store);
		let first = true;
		vi.spyOn(a.store, 'entries').mockImplementation(async (filter) => {
			if (first) {
				first = false;
				await gate;
			}
			return real(filter);
		});
		const flight = a.outbox.kick();
		await vi.waitFor(async () => expect(await lockHeld(a.app)).toBe(true));
		void a.outbox.kick();
		a.outbox.stop();
		release();
		await flight;

		const c = await setup({ start: true, app: a.app, store: a.store });
		await add(a.store, 'two');
		await vi.waitFor(() => expect(c.srv.posts).toHaveLength(1));
		expect(a.srv.posts).toHaveLength(0);
	});

	it('leaves the lock free when stop comes during a flight with a kick pending', async () => {
		const a = await setup({ start: true });
		const gate = gated();
		a.srv.next.push(gate.responder);
		await add(a.store, 'one');
		const flight = a.outbox.kick();
		await vi.waitFor(() => expect(a.srv.posts).toHaveLength(1));
		void a.outbox.kick();
		a.outbox.stop();
		gate.open();
		await flight;
		await vi.waitFor(async () => expect(await lockHeld(a.app)).toBe(false));

		const c = await setup({ start: true, app: a.app, store: a.store });
		await add(a.store, 'two');
		await vi.waitFor(() => expect(c.srv.posts).toHaveLength(1));
		expect(texts(c.srv.posts[0].entries)).toEqual(['two']);
		expect(a.srv.posts).toHaveLength(1);
	});

	it('drains after the old flight settles when stop and start come during it', async () => {
		const a = await setup({ start: true });
		const gate = gated();
		a.srv.next.push(gate.responder);
		await add(a.store, 'one');
		void a.outbox.kick();
		await vi.waitFor(() => expect(a.srv.posts).toHaveLength(1));
		await add(a.store, 'two');
		a.outbox.stop();
		a.outbox.start();
		gate.open();
		await vi.waitFor(() => expect(a.srv.posts).toHaveLength(2));
		expect(texts(a.srv.posts[1].entries)).toEqual(['two']);
		await vi.waitFor(async () => expect(await a.store.entries()).toEqual([]));
	});

	it('neither takes the lease nor sends on kick or retryStuck after stop', async () => {
		const { app, store, srv, outbox } = await setup({ start: true });
		outbox.stop();
		const [id] = await add(store, 'a');
		await updateEntry(internals(store), id, (e) => ({ ...e, state: 'stuck', serverErrors: 5 }));
		await vi.waitFor(async () => expect(await lockHeld(app)).toBe(false));
		await outbox.kick();
		await outbox.retryStuck(id);
		expect((await store.entries())[0]).toMatchObject({ state: 'waiting', serverErrors: 0 });
		expect(srv.posts).toHaveLength(0);
		expect(await lockHeld(app)).toBe(false);
	});
});

describe('timeouts and limits', () => {
	it('times an upload out after 120 s, waiting for the answer or its body, as a transport failure', async () => {
		const { store, srv, time, outbox, current } = await setup({ start: true });
		srv.next.push(never, () => new Response(new ReadableStream({ start() {} }), { status: 200 }));
		await add(store, 'a');
		const flight = outbox.kick();
		await vi.waitFor(() => expect(time.pending()).toEqual([120_000]));
		await time.advance(120_000);
		await flight;
		expect(current().state).toBe('backing_off');
		expect(time.pending()).toEqual([2_000]);

		// The fake clock awaits what a timer starts, so this attempt is kicked rather than timed.
		const second = outbox.kick();
		await vi.waitFor(() => expect(time.pending()).toEqual([120_000]));
		await time.advance(120_000);
		await second;
		expect(time.pending()).toEqual([4_000]);
		expect(srv.posts).toHaveLength(2);
		expect((await store.entries())[0]).toMatchObject({ serverErrors: 0, attempts: 0 });
	});

	it('times refreshIdentity out after 15 s, changing nothing', async () => {
		const { app, srv, time, outbox, current } = await setup();
		const cached: Identity = { ...IDENTITY, fetchedAt: '2026-12-01T00:00:00.000Z' };
		await writeIdentity(app, cached);
		srv.identity.push(never());
		const refreshed = outbox.refreshIdentity();
		await vi.waitFor(() => expect(time.pending()).toEqual([15_000]));
		await time.advance(15_000);
		expect(await refreshed).toBeUndefined();
		expect(await readIdentity(app)).toEqual(cached);
		expect(current().state).toBe('idle');
	});

	it('clamps a retryAfterSeconds beyond what a timer holds', async () => {
		const { store, srv, time, outbox } = await setup({ start: true });
		srv.next.push(all('retry', { retryAfterSeconds: 1e12 }));
		await add(store, 'a');
		await outbox.kick();
		expect(time.pending()).toEqual([2 ** 31 - 1]);
		expect(srv.posts).toHaveLength(1);
	});
});

describe('handlers and gone entries', () => {
	it('commits the handler’s changes only for an entry that is still there', async () => {
		const { store } = await setup();
		await add(store, 'a');
		const [entry] = await store.entries();
		let calls = 0;
		const handler = (tx: Parameters<Parameters<Store['write']>[0]>[0]) =>
			tx.put('notes', { id: `row${calls++}` });
		expect(await acknowledge(internals(store), entry, {}, handler)).toBe(true);
		expect(await acknowledge(internals(store), entry, {}, handler)).toBe(false);
		expect(calls).toBe(2);
		expect(await store.list('notes')).toEqual([{ id: 'row0' }]);
	});

	it('does not apply the handler for an entry discarded in flight', async () => {
		const { store, srv, outbox, current } = await setup();
		const gate = gated();
		srv.next.push(gate.responder);
		const [id] = await add(store, 'a');
		outbox.onApplied(save.procedure, (tx, entry) => tx.put('notes', { id: entry.id }));
		const flight = outbox.kick();
		await vi.waitFor(() => expect(srv.posts).toHaveLength(1));
		expect(await store.discard({ ids: [id] })).toBe(1);
		gate.open();
		await flight;
		expect(await store.list('notes')).toEqual([]);
		expect(current()).toMatchObject({ state: 'idle', waiting: 0 });
	});

	it('counts a handler that always throws as server_error until the entry is stuck', async () => {
		const { store, time, outbox, current } = await setup({ start: true });
		const error = vi.spyOn(console, 'error').mockImplementation(() => undefined);
		outbox.onApplied(save.procedure, () => {
			throw new Error('handler');
		});
		await add(store, 'a');
		await outbox.kick();
		for (let i = 0; i < 4; i++) await time.advance(time.pending()[0]);
		await vi.waitFor(() => expect(current()).toMatchObject({ state: 'blocked', stuck: 1 }));
		expect((await store.entries())[0]).toMatchObject({ state: 'stuck', serverErrors: 5 });
		expect(error).toHaveBeenCalledTimes(5);
		for (const args of error.mock.calls)
			expect(args).toEqual([expect.stringContaining(save.procedure), expect.any(Error)]);
	});
});

describe('notifications and identity', () => {
	it('never fails a committed write or discard when the broadcast throws', async () => {
		const { store } = await setup();
		vi.spyOn(BroadcastChannel.prototype, 'postMessage').mockImplementation(() => {
			throw new Error('post');
		});
		await expect(add(store, 'a')).resolves.toHaveLength(1);
		expect(await store.entries()).toHaveLength(1);
		vi.restoreAllMocks();
		vi.stubGlobal(
			'BroadcastChannel',
			class {
				constructor() {
					throw new Error('construct');
				}
			}
		);
		expect(await store.discard({ states: ['waiting'] })).toBe(1);
		expect(await store.entries()).toEqual([]);
	});

	it('moves to sign_in and sends nothing when the identity is another user’s', async () => {
		const { store, srv, outbox, current } = await setup({ start: true });
		await vi.waitFor(() => expect(current()).toBeDefined());
		srv.identity.push(json(200, { ...IDENTITY, userId: 'u2', username: 'bo' }));
		expect(await outbox.refreshIdentity()).toMatchObject({ userId: 'u2' });
		expect(current().state).toBe('sign_in');
		await add(store, 'a');
		await outbox.kick();
		expect(srv.posts).toHaveLength(0);
	});

	it('does not report an identity it could not store, and leaves the state as it was', async () => {
		const { app, srv, outbox, current } = await setup();
		srv.identity.push(json(401, { error: 'unauthenticated' }));
		await outbox.refreshIdentity();
		expect(current().state).toBe('sign_in');
		const realOpen = indexedDB.open.bind(indexedDB);
		vi.spyOn(indexedDB, 'open').mockImplementation((name, version) => {
			if (name === kitDatabaseName(app)) throw new DOMException('refused', 'UnknownError');
			return realOpen(name, version);
		});
		srv.identity.push(json(200, IDENTITY));
		expect(await outbox.refreshIdentity()).toBeUndefined();
		expect(current().state).toBe('sign_in');
	});
});

describe('lease row without navigator.locks', () => {
	it('retries a lost lease on its own and takes over when the new holder’s tab dies', async () => {
		vi.spyOn(Navigator.prototype, 'locks', 'get').mockReturnValue(undefined!);
		const x = await setup({ start: true });
		await vi.waitFor(() => expect(x.time.pending()).toEqual([10_000]));
		const y = await setup({ start: true, app: x.app, store: x.store });
		// y's tab dies once it leads: its uploads never answer and its timers never run again.
		y.srv.otherwise = never;
		await y.time.advance(30_000);
		await y.outbox.kick();
		const closes = vi.spyOn(IDBDatabase.prototype, 'close');
		await x.time.advance(10_000);
		// x's failed renewal has finished: nothing else will wake it but its own retry.
		await vi.waitFor(() => expect(closes).toHaveBeenCalled());

		await add(x.store, 'one');
		await vi.waitFor(() => expect(y.srv.posts).toHaveLength(1));
		expect(x.srv.posts).toHaveLength(0);
		await x.time.advance(60_000);
		await vi.waitFor(() => expect(x.srv.posts).toHaveLength(1));
		expect(texts(x.srv.posts[0].entries)).toEqual(['one']);
	});
});
