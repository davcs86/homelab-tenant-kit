import { newEntryId } from './entries.js';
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

const markKey = (app: string) => `tk:${app}:signed-out`;

/**
 * The mark of the last sign-out on this device, null once somebody has signed in since. It names nobody; while it is
 * there `readIdentity` answers nobody, whatever the database still holds.
 */
export function signOutMark(app: string): string | null {
	try {
		return localStorage.getItem(markKey(app));
	} catch {
		// Without localStorage the record alone says who is signed in.
		return null;
	}
}

function setMark(app: string, mark: string | null): void {
	try {
		if (mark === null) localStorage.removeItem(markKey(app));
		else localStorage.setItem(markKey(app), mark);
	} catch {
		// As above.
	}
}

export async function readIdentity(app: string): Promise<Identity | undefined> {
	assertApp(app);
	if (signOutMark(app) !== null) return undefined;
	return withKit(app, 'readonly', (s) => request<Identity | undefined>(s.get(CURRENT)));
}

/**
 * Stores the identity the server named, or clears it with `null`, which leaves nobody signed in at once and also when
 * the database refuses. `asked` is `signOutMark` from before the server was asked: after a later sign-out nothing is
 * written.
 */
export async function writeIdentity(
	app: string,
	identity: Identity | null,
	asked = signOutMark(app)
): Promise<void> {
	assertApp(app);
	if (identity === null) setMark(app, newEntryId());
	else if (signOutMark(app) !== asked) return;
	await withKit(app, 'readwrite', (s) => {
		if (identity === null) s.delete(CURRENT);
		else s.put(identity, CURRENT);
	});
	if (identity !== null && signOutMark(app) === asked) setMark(app, null);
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
