import { create, createFileRegistry, type Message } from '@bufbuild/protobuf';
import type { GenMessage } from '@bufbuild/protobuf/codegenv2';
import {
	FieldDescriptorProto_Label,
	FieldDescriptorProto_Type,
	FileDescriptorProtoSchema
} from '@bufbuild/protobuf/wkt';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { uploadSize } from '../src/lib/offline/entries';
import { readPersistAnswer } from '../src/lib/offline/identity';
import { internals } from '../src/lib/offline/store';
import {
	OfflineError,
	openStore,
	readIdentity,
	removeIdentity,
	signOutMark,
	writeIdentity,
	type Identity,
	type Store
} from '../src/lib/offline';

// A one-field message built at test time, so the test needs no generated code.
const registry = createFileRegistry(
	create(FileDescriptorProtoSchema, {
		name: 'offline/v1/test.proto',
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

const collections = { notes: { keyPath: 'id', indexes: { byTitle: 'title' } } };
let counter = 0;
const freshApp = () => `app${Date.now()}-${counter++}`;
const open = (app: string, userId = 'u1', version = 1) =>
	openStore({ app, userId, version, collections });

const opened: Store[] = [];
const track = async (p: Promise<Store>) => {
	const s = await p;
	opened.push(s);
	return s;
};
afterEach(async () => {
	for (const s of opened.splice(0)) await s.destroy().catch(() => undefined);
});

describe('write', () => {
	it('commits a row and its entry together', async () => {
		const store = await track(open(freshApp()));
		const id = await store.write((tx) => {
			tx.put('notes', { id: 'a', title: 'one' });
			return tx.enqueue(save, note('one'), { group: 'g' });
		});
		expect(await store.read('notes', 'a')).toEqual({ id: 'a', title: 'one' });
		const entries = await store.entries();
		expect(entries).toHaveLength(1);
		expect(entries[0]).toMatchObject({
			id,
			userId: 'u1',
			method: '/offline.v1.NoteService/Save',
			body: { text: 'one' },
			state: 'waiting',
			attempts: 0,
			serverErrors: 0,
			group: 'g'
		});
		expect(new Date(entries[0].createdAt).toISOString()).toBe(entries[0].createdAt);
	});

	it('leaves neither when the callback throws', async () => {
		const store = await track(open(freshApp()));
		await expect(
			store.write((tx) => {
				tx.put('notes', { id: 'a' });
				tx.enqueue(save, note('x'));
				throw new Error('boom');
			})
		).rejects.toThrow('boom');
		expect(await store.read('notes', 'a')).toBeUndefined();
		expect(await store.entries()).toEqual([]);
	});

	it('leaves nothing when the callback throws after awaiting, and commits whole when it awaits something unrelated', async () => {
		const store = await track(open(freshApp()));
		await expect(
			store.write(async (tx) => {
				tx.put('notes', { id: 'a' });
				await new Promise((r) => setTimeout(r, 20));
				tx.enqueue(save, note('x'));
				throw new Error('late');
			})
		).rejects.toThrow('late');
		expect(await store.list('notes')).toEqual([]);
		expect(await store.entries()).toEqual([]);

		await store.write(async (tx) => {
			tx.put('notes', { id: 'b' });
			await new Promise((r) => setTimeout(r, 20));
			tx.enqueue(save, note('y'));
		});
		expect(await store.read('notes', 'b')).toEqual({ id: 'b' });
		expect(await store.entries()).toHaveLength(1);
	});

	it('refuses a transaction used after the write finished, and an unknown collection', async () => {
		const store = await track(open(freshApp()));
		let kept!: Parameters<Parameters<Store['write']>[0]>[0];
		await store.write((tx) => {
			kept = tx;
		});
		expect(() => kept.put('notes', { id: 'late' })).toThrow(OfflineError);
		await expect(store.write((tx) => tx.put('nope', {}))).rejects.toMatchObject({ code: 'schema' });
		await expect(store.write((tx) => tx.put('__outbox', {}))).rejects.toMatchObject({
			code: 'schema'
		});
		expect(await store.list('notes')).toEqual([]);
	});

	it('returns entries in enqueue order across writes', async () => {
		const store = await track(open(freshApp()));
		for (let i = 0; i < 12; i++)
			await store.write((tx) => {
				tx.enqueue(save, note(`a${i}`));
				tx.enqueue(save, note(`b${i}`));
			});
		const texts = (await store.entries()).map((e) => (e.body as { text: string }).text);
		expect(texts).toEqual(Array.from({ length: 12 }, (_, i) => [`a${i}`, `b${i}`]).flat());
	});

	it('generates 22-character base64url ids, all different', async () => {
		const store = await track(open(freshApp()));
		const ids = await store.write((tx) =>
			Array.from({ length: 200 }, () => tx.enqueue(save, note('x')))
		);
		for (const id of ids) expect(id).toMatch(/^[A-Za-z0-9_-]{22}$/);
		expect(new Set(ids).size).toBe(200);
	});
});

describe('enqueue limits', () => {
	it('accepts an entry of exactly 48 000 bytes and refuses one byte more, storing nothing', async () => {
		const store = await track(open(freshApp()));
		await store.write((tx) => tx.enqueue(save, note('x')));
		const [one] = await store.entries();
		const overhead = uploadSize(one) - 1;
		await store.discard({});

		await store.write((tx) => tx.enqueue(save, note('x'.repeat(48_000 - overhead))));
		const [exact] = await store.entries();
		expect(uploadSize(exact)).toBe(48_000);
		await store.discard({});

		await expect(
			store.write((tx) => {
				tx.put('notes', { id: 'a' });
				tx.enqueue(save, note('x'.repeat(48_000 - overhead + 1)));
			})
		).rejects.toMatchObject({ code: 'too_large' });
		expect(await store.entries()).toEqual([]);
		expect(await store.list('notes')).toEqual([]);
	});

	it('counts UTF-8 bytes, not characters', async () => {
		const store = await track(open(freshApp()));
		await expect(
			store.write((tx) => tx.enqueue(save, note('é'.repeat(24_000))))
		).rejects.toMatchObject({ code: 'too_large' });
	});

	it('throws schema for a message that does not match the schema', async () => {
		const store = await track(open(freshApp()));
		const bad = { $typeName: 'offline.v1.Note', text: 5 } as unknown as Note;
		await expect(store.write((tx) => tx.enqueue(save, bad))).rejects.toMatchObject({
			code: 'schema'
		});
		expect(await store.entries()).toEqual([]);
	});
});

describe('isolation and groups', () => {
	it('keeps two users apart', async () => {
		const app = freshApp();
		const a = await track(open(app, 'alice'));
		const b = await track(open(app, 'bob'));
		await a.write((tx) => {
			tx.put('notes', { id: 'n', title: 'alice' });
			tx.enqueue(save, note('alice'));
		});
		expect(await b.read('notes', 'n')).toBeUndefined();
		expect(await b.list('notes')).toEqual([]);
		expect(await b.entries()).toEqual([]);
		expect(await a.entries()).toHaveLength(1);
		expect((await a.entries())[0].userId).toBe('alice');
	});

	it('lists, filters and discards by group and state in one pass', async () => {
		const store = await track(open(freshApp()));
		await store.write((tx) => {
			tx.enqueue(save, note('1'), { group: 'ride' });
			tx.enqueue(save, note('2'), { group: 'ride' });
			tx.enqueue(save, note('3'), { group: 'other' });
			tx.enqueue(save, note('4'));
		});
		expect(await store.entries({ group: 'ride' })).toHaveLength(2);
		expect(await store.entries({ states: ['refused'] })).toEqual([]);
		expect(await store.discard({ group: 'ride', states: ['refused'] })).toBe(0);
		expect(await store.discard({ group: 'ride', states: ['waiting'] })).toBe(2);
		const left = await store.entries();
		expect(left.map((e) => e.group)).toEqual(['other', undefined]);
		expect(await store.discard({ ids: [left[1].id] })).toBe(1);
		expect(await store.entries()).toHaveLength(1);
	});

	it('lists by index and range, with a limit', async () => {
		const store = await track(open(freshApp()));
		await store.write((tx) => {
			for (const [id, title] of [
				['1', 'b'],
				['2', 'a'],
				['3', 'c']
			])
				tx.put('notes', { id, title });
		});
		expect(
			(await store.list<{ id: string }>('notes', { index: 'byTitle' })).map((r) => r.id)
		).toEqual(['2', '1', '3']);
		expect(await store.list('notes', { limit: 2 })).toHaveLength(2);
		expect(
			await store.list('notes', { index: 'byTitle', range: IDBKeyRange.lowerBound('b') })
		).toHaveLength(2);
	});

	it('destroy removes the database', async () => {
		const app = freshApp();
		const store = await open(app);
		await store.write((tx) => tx.put('notes', { id: 'a' }));
		await store.destroy();
		const names = (await indexedDB.databases()).map((d) => d.name);
		expect(names).not.toContain(`tk:${app}:u:u1`);
		const again = await track(open(app));
		expect(await again.list('notes')).toEqual([]);
	});

	it('upgrades a database to a new version, adding a collection and running migrate', async () => {
		const app = freshApp();
		const v1 = await open(app);
		await v1.write((tx) => tx.put('notes', { id: 'keep' }));
		await v1.write((tx) => tx.enqueue(save, note('kept')));
		const froms: number[] = [];
		const v2 = await track(
			openStore({
				app,
				userId: 'u1',
				version: 2,
				collections: { ...collections, rides: { keyPath: 'id' } },
				migrate: (_db, from) => froms.push(from)
			})
		);
		expect(froms).toEqual([1]);
		await v2.write((tx) => tx.put('rides', { id: 'r' }));
		expect(await v2.read('notes', 'keep')).toEqual({ id: 'keep' });
		expect(await v2.entries()).toHaveLength(1);
	});
});

describe('identity and persistence', () => {
	const identity: Identity = {
		userId: 'u1',
		username: 'ana',
		permissions: ['a.read'],
		sessionExpiresAt: null,
		sliding: true,
		fetchedAt: '2026-12-16T00:00:00.000Z'
	};

	it('round-trips and clears with null', async () => {
		const app = freshApp();
		expect(await readIdentity(app)).toBeUndefined();
		await writeIdentity(app, identity);
		expect(await readIdentity(app)).toEqual(identity);
		await writeIdentity(app, { ...identity, username: 'bo' });
		expect((await readIdentity(app))?.username).toBe('bo');
		await writeIdentity(app, null);
		expect(await readIdentity(app)).toBeUndefined();
	});

	const marks = (app: string) => Object.entries(localStorage).filter(([key]) => key.includes(app));

	it('a sign-out leaves nobody, though the database refuses, until the server names somebody', async () => {
		const app = freshApp();
		await writeIdentity(app, identity);
		const refuses = vi.spyOn(IDBObjectStore.prototype, 'delete').mockImplementation(() => {
			throw new DOMException('refused', 'UnknownError');
		});
		await expect(writeIdentity(app, null)).rejects.toMatchObject({ name: 'OfflineError' });
		refuses.mockRestore();
		expect(await readIdentity(app)).toBeUndefined();
		// Its mark names no person.
		expect(marks(app)).toHaveLength(1);
		expect(JSON.stringify(marks(app))).not.toMatch(/u1|ana/);

		await writeIdentity(app, { ...identity, username: 'bo' });
		expect((await readIdentity(app))?.username).toBe('bo');
		expect(JSON.stringify(marks(app))).not.toMatch(/u1|ana|bo/);
	});

	it('a sign-out that waits for a silent database has left nobody already', async () => {
		const app = freshApp();
		await writeIdentity(app, identity);
		const silent = vi
			.spyOn(indexedDB, 'open')
			.mockReturnValue(document.createElement('i') as unknown as IDBOpenDBRequest);
		void writeIdentity(app, null);
		silent.mockRestore();
		expect(await readIdentity(app)).toBeUndefined();
	});

	it('an identity the server named before a sign-out is not written after it', async () => {
		const app = freshApp();
		const asked = signOutMark(app);
		await writeIdentity(app, null);
		await writeIdentity(app, identity, asked);
		expect(await readIdentity(app)).toBeUndefined();
		// Asked after it, it is.
		await writeIdentity(app, identity, signOutMark(app));
		expect(await readIdentity(app)).toEqual(identity);
	});

	it('nor once somebody else has signed in after that sign-out, and says so', async () => {
		const app = freshApp();
		const next = { ...identity, userId: 'u2' };
		for (const round of ['the first sign-out on this device', 'a later one']) {
			const asked = signOutMark(app);
			await writeIdentity(app, null);
			// Two tabs of the next person ask who it is, one after the other's answer is stored.
			const since = signOutMark(app);
			expect(await writeIdentity(app, next, since), round).toBe(true);
			expect(await writeIdentity(app, next, since), round).toBe(true);
			expect(await writeIdentity(app, identity, asked), round).toBe(false);
			expect(await readIdentity(app), round).toEqual(next);
		}
	});

	it('nor when the sign-out comes while the database opens', async () => {
		const app = freshApp();
		await writeIdentity(app, identity);
		const written = writeIdentity(app, identity);
		const cleared = writeIdentity(app, null);
		expect(await written).toBe(false);
		await cleared;
		expect(await readIdentity(app)).toBeUndefined();
	});

	it('without localStorage a sign-out still deletes the record, and the next sign-in stores one', async () => {
		vi.spyOn(window, 'localStorage', 'get').mockImplementation(() => {
			throw new DOMException('denied', 'SecurityError');
		});
		const app = freshApp();
		await writeIdentity(app, identity);
		expect(await readIdentity(app)).toEqual(identity);
		await writeIdentity(app, null);
		expect(await readIdentity(app)).toBeUndefined();
		await writeIdentity(app, identity);
		expect(await readIdentity(app)).toEqual(identity);
	});

	it('removeIdentity removes only the record of the user it names', async () => {
		const app = freshApp();
		await removeIdentity(app, 'u1');
		await writeIdentity(app, { ...identity, userId: 'u2' });
		await removeIdentity(app, 'u1');
		expect((await readIdentity(app))?.userId).toBe('u2');
		await removeIdentity(app, 'u2');
		expect(await readIdentity(app)).toBeUndefined();
	});

	it('removeIdentity never deletes a record another tab writes while it compares', async () => {
		const app = freshApp();
		await writeIdentity(app, identity);
		const transactions = vi.spyOn(IDBDatabase.prototype, 'transaction');
		const realGet = IDBObjectStore.prototype.get;
		let writing: Promise<boolean> | undefined;
		// The other tab's write is asked for the moment the record has been read for the comparison.
		vi.spyOn(IDBObjectStore.prototype, 'get').mockImplementation(function (
			this: IDBObjectStore,
			key
		) {
			const request = realGet.call(this, key);
			if (this.name === 'identity' && this.transaction.mode === 'readwrite')
				writing ??= writeIdentity(app, { ...identity, userId: 'u2' });
			return request;
		});
		await removeIdentity(app, 'u1');
		expect(transactions.mock.calls.filter(([, mode]) => mode === 'readwrite')).toHaveLength(2);
		expect(writing).toBeDefined();
		await writing;
		expect((await readIdentity(app))?.userId).toBe('u2');
	});

	it('removeIdentity rejects when the record cannot be deleted, leaving it', async () => {
		const app = freshApp();
		await writeIdentity(app, identity);
		vi.spyOn(IDBObjectStore.prototype, 'delete').mockImplementation(() => {
			throw new DOMException('refused', 'UnknownError');
		});
		await expect(removeIdentity(app, 'u1')).rejects.toMatchObject({ name: 'OfflineError' });
		vi.restoreAllMocks();
		expect(await readIdentity(app)).toEqual(identity);
	});

	it('asks the browser to persist once and records the answer in the kit database', async () => {
		const app = freshApp();
		const persist = vi.spyOn(navigator.storage, 'persist').mockResolvedValue(true);
		const store = await track(open(app));
		await store.write((tx) => tx.put('notes', { id: 'a' }));
		await store.write((tx) => tx.put('notes', { id: 'b' }));
		await vi.waitFor(async () =>
			expect(await readPersistAnswer(app)).toMatchObject({ granted: true })
		);
		const second = await track(open(app, 'u2'));
		await second.write((tx) => tx.put('notes', { id: 'c' }));
		await vi.waitFor(() => expect(persist).toHaveBeenCalledTimes(1));
	});
});

describe('storage failures', () => {
	it('rejects openStore with storage_unavailable when indexedDB.open throws or fails', async () => {
		const spy = vi.spyOn(indexedDB, 'open').mockImplementation(() => {
			throw new DOMException('denied', 'SecurityError');
		});
		await expect(open(freshApp())).rejects.toMatchObject({
			code: 'storage_unavailable',
			reason: 'blocked'
		});
		spy.mockImplementation(() => {
			const req = {} as IDBOpenDBRequest;
			setTimeout(() => {
				Object.defineProperty(req, 'error', { value: new DOMException('x', 'UnknownError') });
				req.onerror?.(new Event('error'));
			});
			return req;
		});
		await expect(open(freshApp())).rejects.toMatchObject({
			code: 'storage_unavailable',
			reason: 'blocked'
		});
	});

	it('rejects a write aborted by QuotaExceededError with storage_unavailable and stores nothing', async () => {
		const store = await track(open(freshApp()));
		const real = IDBDatabase.prototype.transaction;
		vi.spyOn(IDBDatabase.prototype, 'transaction').mockImplementation(function (
			this: IDBDatabase,
			...args: Parameters<IDBDatabase['transaction']>
		) {
			const tx = real.apply(this, args);
			if (args[1] === 'readwrite') {
				Object.defineProperty(tx, 'error', {
					value: new DOMException('full', 'QuotaExceededError')
				});
				queueMicrotask(() => tx.abort());
			}
			return tx;
		});
		const err = await store
			.write((tx) => {
				tx.put('notes', { id: 'a' });
				tx.enqueue(save, note('x'));
			})
			.catch((e: unknown) => e);
		expect(err).toBeInstanceOf(OfflineError);
		expect(err).toMatchObject({ code: 'storage_unavailable', reason: 'full' });
		vi.restoreAllMocks();
		expect(await store.list('notes')).toEqual([]);
		expect(await store.entries()).toEqual([]);
	});

	it('says why a store that worked stopped: a newer version, a sign-out, or the browser (KIT-52)', async () => {
		const settle = (request: IDBOpenDBRequest) =>
			new Promise<void>((resolve, reject) => {
				request.onsuccess = () => {
					// Deleting a database gives none back.
					(request.result as IDBDatabase | undefined)?.close();
					resolve();
				};
				request.onerror = () => reject(request.error);
			});
		const ends: [string, (name: string) => Promise<void> | void][] = [
			['updated', (name) => settle(indexedDB.open(name, 2))],
			['signed_out', (name) => settle(indexedDB.deleteDatabase(name))]
		];
		for (const [reason, end] of ends) {
			const app = freshApp();
			const store = await track(open(app));
			await end(`tk:${app}:u:u1`);
			for (const use of [
				() => store.write((tx) => tx.put('notes', { id: 'a' })),
				() => store.read('notes', 'a'),
				() => store.entries()
			])
				await expect(use(), reason).rejects.toMatchObject({ code: 'storage_unavailable', reason });
		}
		const dropped = await track(open(freshApp()));
		internals(dropped).db.close();
		await expect(dropped.list('notes')).rejects.toMatchObject({ reason: 'blocked' });
	});
});

describe('durability', () => {
	it('applies every write transaction with strict durability', async () => {
		const app = freshApp();
		const real = IDBDatabase.prototype.transaction;
		const seen: string[] = [];
		vi.spyOn(IDBDatabase.prototype, 'transaction').mockImplementation(function (
			this: IDBDatabase,
			...args: Parameters<IDBDatabase['transaction']>
		) {
			const tx = real.apply(this, args);
			if (args[1] === 'readwrite') seen.push(tx.durability);
			return tx;
		});
		const store = await track(open(app));
		await store.write((tx) => {
			tx.put('notes', { id: 'a' });
			tx.enqueue(save, note('x'));
		});
		await store.discard({});
		await writeIdentity(app, null);
		expect(seen.length).toBeGreaterThanOrEqual(3);
		expect(new Set(seen)).toEqual(new Set(['strict']));
	});
});

describe('database names', () => {
	it('refuses an app that is not a tenant name', async () => {
		for (const app of ['a:u:b', 'A', '-a', '', 'a/b'])
			await expect(open(app)).rejects.toMatchObject({ code: 'schema' });
		await expect(readIdentity('a:u:b')).rejects.toMatchObject({ code: 'schema' });
		await expect(writeIdentity('a:u:b', null)).rejects.toMatchObject({ code: 'schema' });
	});

	it('does not let an app and a user spell the same database', async () => {
		const stamp = Date.now();
		const a = await track(open(`a${stamp}`, 'b:u:c'));
		const b = await track(open(`a${stamp}-u-b`, 'c'));
		await a.write((tx) => tx.put('notes', { id: 'only-a' }));
		expect(await b.list('notes')).toEqual([]);
	});

	it('round-trips a user id with separators to its own store', async () => {
		const app = freshApp();
		const first = await open(app, 'x:/y');
		await first.write((tx) => tx.put('notes', { id: 'n' }));
		const again = await track(open(app, 'x:/y'));
		expect(await again.read('notes', 'n')).toEqual({ id: 'n' });
		expect((await indexedDB.databases()).map((d) => d.name)).toContain(`tk:${app}:u:x%3A%2Fy`);
	});
});

describe('open failures', () => {
	it('rejects a blocked open and closes the connection when it finally succeeds', async () => {
		const app = freshApp();
		const name = `tk:${app}:u:u1`;
		const held = await new Promise<IDBDatabase>((resolve, reject) => {
			const r = indexedDB.open(name, 1);
			r.onsuccess = () => resolve(r.result);
			r.onerror = () => reject(r.error);
		});
		await expect(open(app, 'u1', 2)).rejects.toMatchObject({ code: 'storage_unavailable' });
		const close = vi.spyOn(IDBDatabase.prototype, 'close');
		held.close();
		// The pending upgrade now runs; the late connection must be closed (held's close is the first call).
		await vi.waitFor(() => expect(close).toHaveBeenCalledTimes(2));
		const blocked = await new Promise<boolean>((resolve, reject) => {
			let wasBlocked = false;
			const del = indexedDB.deleteDatabase(name);
			del.onblocked = () => (wasBlocked = true);
			del.onsuccess = () => resolve(wasBlocked);
			del.onerror = () => reject(del.error);
		});
		expect(blocked).toBe(false);
	});

	it('leaves no unhandled rejection when a kit transaction aborts under a failing callback', async () => {
		const seen: unknown[] = [];
		const listener = (e: PromiseRejectionEvent) => {
			seen.push(e.reason);
			e.preventDefault();
		};
		window.addEventListener('unhandledrejection', listener);
		vi.spyOn(IDBObjectStore.prototype, 'put').mockImplementation(function (this: IDBObjectStore) {
			this.transaction.abort();
			throw new DOMException('bad', 'DataError');
		});
		const identity = { userId: 'u' } as Identity;
		await expect(writeIdentity(freshApp(), identity)).rejects.toBeDefined();
		await new Promise((r) => setTimeout(r, 100));
		window.removeEventListener('unhandledrejection', listener);
		expect(seen).toEqual([]);
	});
});
