import type { Message } from '@bufbuild/protobuf';
import type { GenMessage } from '@bufbuild/protobuf/codegenv2';
import {
	buildEntry,
	matches,
	OUTBOX_STORE,
	type Entry,
	type EntryFilter,
	type EntryState
} from './entries.js';
import {
	assertApp,
	classify,
	done,
	OfflineError,
	request,
	type OfflineErrorReason
} from './errors.js';
import { persistOnce } from './identity.js';
import { notifyChanged } from './lock.js';

export type Collections = Record<
	string,
	{ keyPath: string | string[]; indexes?: Record<string, string | string[]> }
>;

export type OpenOptions = {
	app: string;
	userId: string;
	version: number;
	collections: Collections;
	migrate?: (db: IDBDatabase, from: number) => void;
};

/** Operations are buffered and applied after the callback settles: a read-then-put in it is not isolated from a concurrent write. */
export interface WriteTx {
	put(collection: string, value: unknown): void;
	delete(collection: string, key: IDBValidKey): void;
	enqueue<Req extends Message>(
		method: { procedure: string; input: GenMessage<Req> },
		message: Req,
		opts?: { group?: string }
	): string;
}

export interface Store {
	write<T>(fn: (tx: WriteTx) => T | Promise<T>): Promise<T>;
	read<T>(collection: string, key: IDBValidKey): Promise<T | undefined>;
	list<T>(
		collection: string,
		opts?: { index?: string; range?: IDBKeyRange; limit?: number }
	): Promise<T[]>;
	entries(filter?: { group?: string; states?: EntryState[] }): Promise<Entry[]>;
	discard(filter: { group?: string; ids?: string[]; states?: EntryState[] }): Promise<number>;
	destroy(): Promise<void>;
}

/** The kit's own access to a store, for the outbox; not part of `Store`. */
export type StoreInternals = {
	app: string;
	userId: string;
	db: IDBDatabase;
	/** `write`, with `also` adding raw outbox operations to the same transaction. */
	writeWith<T>(
		fn: (tx: WriteTx) => T | Promise<T>,
		also?: (tx: IDBTransaction) => void
	): Promise<T>;
};

const internalsOf = new WeakMap<Store, StoreInternals>();

export function internals(store: Store): StoreInternals {
	const found = internalsOf.get(store);
	if (!found) throw new OfflineError('schema', 'the store was not opened by openStore');
	return found;
}

type Op =
	| { kind: 'put'; collection: string; value: unknown }
	| { kind: 'delete'; collection: string; key: IDBValidKey }
	| { kind: 'enqueue'; entry: Entry };

export const userDatabaseName = (app: string, userId: string) =>
	`tk:${app}:u:${encodeURIComponent(userId)}`;

function createStores(db: IDBDatabase, tx: IDBTransaction, collections: Collections) {
	if (!db.objectStoreNames.contains(OUTBOX_STORE)) {
		const outbox = db.createObjectStore(OUTBOX_STORE, { autoIncrement: true });
		outbox.createIndex('id', 'id', { unique: true });
	}
	for (const [name, spec] of Object.entries(collections)) {
		const store = db.objectStoreNames.contains(name)
			? tx.objectStore(name)
			: db.createObjectStore(name, { keyPath: spec.keyPath });
		for (const [index, path] of Object.entries(spec.indexes ?? {}))
			if (!store.indexNames.contains(index)) store.createIndex(index, path);
	}
}

/** Opens the database; another tab that closes it later is told to `onClosed`. */
function openDatabase(
	o: OpenOptions,
	onClosed: (reason: OfflineErrorReason) => void
): Promise<IDBDatabase> {
	return new Promise((resolve, reject) => {
		let open: IDBOpenDBRequest;
		let settled = false;
		try {
			assertApp(o.app);
			open = indexedDB.open(userDatabaseName(o.app, o.userId), o.version);
		} catch (e) {
			reject(classify(e));
			return;
		}
		open.onupgradeneeded = (event) => {
			try {
				createStores(open.result, open.transaction!, o.collections);
				o.migrate?.(open.result, event.oldVersion);
			} catch (e) {
				open.transaction?.abort();
				reject(classify(e));
			}
		};
		open.onsuccess = () => {
			// A blocked open already told the caller it failed: nobody would close this connection.
			if (settled) return open.result.close();
			// A newer tab upgrading the schema, or a sign-out that deletes the database, must not wait on this one.
			open.result.onversionchange = (event) => {
				onClosed(event.newVersion === null ? 'signed_out' : 'updated');
				open.result.close();
			};
			resolve(open.result);
		};
		open.onerror = () => reject(classify(open.error));
		open.onblocked = () => {
			settled = true;
			reject(
				new OfflineError('storage_unavailable', 'the database is blocked by another tab', {
					reason: 'blocked'
				})
			);
		};
	});
}

/**
 * Opens the current user's database. A `write` callback only records operations, which are applied in one
 * IndexedDB transaction after it settles: it may await anything, and a throw anywhere leaves nothing behind.
 */
export async function openStore(o: OpenOptions): Promise<Store> {
	if (OUTBOX_STORE in o.collections)
		throw new OfflineError('schema', `${OUTBOX_STORE} is reserved for the outbox`);
	let closed: OfflineErrorReason | undefined;
	const db = await openDatabase(o, (reason) => (closed = reason));
	const declared = new Set(Object.keys(o.collections));
	const known = (name: string) => {
		if (!declared.has(name)) throw new OfflineError('schema', `unknown collection ${name}`);
		return name;
	};

	const run = async <T>(fn: () => Promise<T>): Promise<T> => {
		try {
			return await fn();
		} catch (e) {
			const error = classify(e);
			// A closed connection says only that it is closed.
			if (closed && error instanceof OfflineError && error.code === 'storage_unavailable')
				throw new OfflineError(error.code, error.message, { cause: e, reason: closed });
			throw error;
		}
	};

	const apply = (ops: Op[], also?: (tx: IDBTransaction) => void): Promise<void> => {
		if (ops.length === 0 && !also) return Promise.resolve();
		const names = new Set(ops.map((op) => (op.kind === 'enqueue' ? OUTBOX_STORE : op.collection)));
		if (also) names.add(OUTBOX_STORE);
		const tx = db.transaction([...names], 'readwrite', { durability: 'strict' });
		const finished = done(tx);
		try {
			for (const op of ops) {
				if (op.kind === 'put') tx.objectStore(op.collection).put(op.value);
				else if (op.kind === 'delete') tx.objectStore(op.collection).delete(op.key);
				else tx.objectStore(OUTBOX_STORE).add(op.entry);
			}
			also?.(tx);
		} catch (e) {
			finished.catch(() => undefined);
			tx.abort();
			throw e;
		}
		return finished;
	};

	let persisted = false;

	const writeWith: StoreInternals['writeWith'] = (fn, also) =>
		run(async () => {
			const ops: Op[] = [];
			let open = true;
			const live = () => {
				if (!open) throw new OfflineError('schema', 'the write transaction has finished');
			};
			const tx: WriteTx = {
				put(collection, value) {
					live();
					ops.push({ kind: 'put', collection: known(collection), value });
				},
				delete(collection, key) {
					live();
					ops.push({ kind: 'delete', collection: known(collection), key });
				},
				enqueue(method, message, opts) {
					live();
					const entry = buildEntry(o.userId, method, message, opts?.group);
					ops.push({ kind: 'enqueue', entry });
					return entry.id;
				}
			};
			let result: Awaited<ReturnType<typeof fn>>;
			try {
				result = await fn(tx);
			} finally {
				open = false;
			}
			await apply(ops, also);
			if (ops.some((op) => op.kind === 'enqueue')) notifyChanged(o.app, o.userId);
			if (!persisted) {
				persisted = true;
				void persistOnce(o.app);
			}
			return result as never;
		});

	const store: Store = {
		write: (fn) => writeWith(fn),

		read: (collection, key) =>
			run(async () => {
				const tx = db.transaction(known(collection), 'readonly');
				return await request(tx.objectStore(collection).get(key));
			}),

		list: (collection, opts) =>
			run(async () => {
				const tx = db.transaction(known(collection), 'readonly');
				const store = tx.objectStore(collection);
				const source = opts?.index ? store.index(opts.index) : store;
				return await request(source.getAll(opts?.range, opts?.limit));
			}),

		entries: (filter = {}) =>
			run(async () => {
				const tx = db.transaction(OUTBOX_STORE, 'readonly');
				const all = await request<Entry[]>(tx.objectStore(OUTBOX_STORE).getAll());
				return all.filter((e) => matches(e, filter));
			}),

		discard: (filter: EntryFilter) =>
			run(async () => {
				const tx = db.transaction(OUTBOX_STORE, 'readwrite', { durability: 'strict' });
				const finished = done(tx);
				let count = 0;
				const cursor = tx.objectStore(OUTBOX_STORE).openCursor();
				cursor.onsuccess = () => {
					const c = cursor.result;
					if (!c) return;
					if (matches(c.value as Entry, filter)) {
						c.delete();
						count++;
					}
					c.continue();
				};
				await finished;
				if (count > 0) notifyChanged(o.app, o.userId);
				return count;
			}),

		destroy: () =>
			run(
				() =>
					new Promise<void>((resolve, reject) => {
						db.close();
						const del = indexedDB.deleteDatabase(userDatabaseName(o.app, o.userId));
						del.onsuccess = () => resolve();
						del.onerror = () => reject(classify(del.error));
					})
			)
	};
	internalsOf.set(store, { app: o.app, userId: o.userId, db, writeWith });
	return store;
}
