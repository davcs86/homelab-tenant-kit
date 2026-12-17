import { assertApp, classify, done, OfflineError, request } from './errors.js';

export type Identity = {
	userId: string;
	username: string;
	permissions: string[];
	sessionExpiresAt: string | null;
	sliding: boolean;
	fetchedAt: string;
};

export const IDENTITY_STORE = 'identity';
export const LEASE_STORE = 'lease';
export const META_STORE = 'meta';
const CURRENT = 'current';

export const kitDatabaseName = (app: string) => `tk:${app}:kit`;

/** The kit's own database for an app: the identity record, the drain lease and the storage-persistence answer. */
export function openKitDatabase(app: string): Promise<IDBDatabase> {
	return new Promise((resolve, reject) => {
		let open: IDBOpenDBRequest;
		let settled = false;
		try {
			assertApp(app);
			open = indexedDB.open(kitDatabaseName(app), 1);
		} catch (e) {
			reject(classify(e));
			return;
		}
		open.onupgradeneeded = () => {
			for (const name of [IDENTITY_STORE, LEASE_STORE, META_STORE])
				if (!open.result.objectStoreNames.contains(name)) open.result.createObjectStore(name);
		};
		open.onsuccess = () => {
			// A blocked open already told the caller it failed: nobody would close this connection.
			if (settled) return open.result.close();
			open.result.onversionchange = () => open.result.close();
			resolve(open.result);
		};
		open.onerror = () => reject(classify(open.error));
		open.onblocked = () => {
			settled = true;
			reject(new OfflineError('storage_unavailable', 'the kit database is blocked'));
		};
	});
}

export async function withKit<T>(
	app: string,
	mode: IDBTransactionMode,
	fn: (store: IDBObjectStore) => Promise<T> | T,
	storeName = IDENTITY_STORE
): Promise<T> {
	const db = await openKitDatabase(app);
	try {
		const tx = db.transaction(storeName, mode, { durability: 'strict' });
		const finished = done(tx);
		finished.catch(() => undefined);
		const result = await fn(tx.objectStore(storeName));
		await finished;
		return result;
	} catch (e) {
		throw classify(e);
	} finally {
		db.close();
	}
}

export function readIdentity(app: string): Promise<Identity | undefined> {
	return withKit(app, 'readonly', (s) => request<Identity | undefined>(s.get(CURRENT)));
}

/** Stores the identity of the person signed in, or clears it with `null`. */
export async function writeIdentity(app: string, identity: Identity | null): Promise<void> {
	await withKit(app, 'readwrite', (s) => {
		if (identity === null) s.delete(CURRENT);
		else s.put(identity, CURRENT);
	});
}

/** Removes the stored identity only if it is userId's: the comparison and the delete are one transaction. */
export async function removeIdentity(app: string, userId: string): Promise<void> {
	await withKit(app, 'readwrite', async (s) => {
		const current = await request<Identity | undefined>(s.get(CURRENT));
		if (current?.userId === userId) s.delete(CURRENT);
	});
}

const PERSIST_KEY = 'persist';

/** Asks the browser once to keep this origin's storage, and records the answer. Never throws. */
export async function persistOnce(app: string): Promise<void> {
	try {
		const asked = await withKit(app, 'readonly', (s) => request(s.get(PERSIST_KEY)), META_STORE);
		if (asked !== undefined || !navigator.storage?.persist) return;
		const granted = await navigator.storage.persist();
		await withKit(
			app,
			'readwrite',
			(s) => {
				s.put({ granted, askedAt: new Date().toISOString() }, PERSIST_KEY);
			},
			META_STORE
		);
	} catch {
		// Persistence is a courtesy; a refusal must not fail the write that asked.
	}
}

export const readPersistAnswer = (app: string) =>
	withKit(
		app,
		'readonly',
		(s) => request<{ granted: boolean; askedAt: string } | undefined>(s.get(PERSIST_KEY)),
		META_STORE
	);
