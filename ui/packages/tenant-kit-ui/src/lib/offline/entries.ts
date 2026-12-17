import { toJson, type JsonValue, type Message } from '@bufbuild/protobuf';
import type { GenMessage } from '@bufbuild/protobuf/codegenv2';
import { classify, done, OfflineError } from './errors.js';
import type { StoreInternals, WriteTx } from './store.js';

export type EntryState = 'waiting' | 'refused' | 'stuck';

export type Entry = {
	id: string;
	userId: string;
	method: string;
	body: JsonValue;
	createdAt: string;
	state: EntryState;
	attempts: number;
	serverErrors: number;
	refusal?: { name: string; field?: string };
	group?: string;
};

export const OUTBOX_STORE = '__outbox';
export const MAX_ENTRY_BYTES = 48_000;

const BASE64URL = /[+/=]/g;

/** 16 random bytes, base64url: the entry id is the idempotency key. */
export function newEntryId(): string {
	const bytes = crypto.getRandomValues(new Uint8Array(16));
	return btoa(String.fromCharCode(...bytes)).replace(BASE64URL, (c) =>
		c === '+' ? '-' : c === '/' ? '_' : ''
	);
}

/** Builds an entry for `message`, throwing `schema` when it does not fit the schema and `too_large` over 48 KB. */
export function buildEntry<Req extends Message>(
	userId: string,
	method: { procedure: string; input: GenMessage<Req> },
	message: Req,
	group?: string
): Entry {
	let body: JsonValue;
	try {
		body = toJson(method.input, message);
	} catch (e) {
		throw new OfflineError('schema', `the message does not match ${method.procedure}'s request`, {
			cause: e
		});
	}
	const entry: Entry = {
		id: newEntryId(),
		userId,
		method: method.procedure,
		body,
		createdAt: new Date().toISOString(),
		state: 'waiting',
		attempts: 0,
		serverErrors: 0
	};
	if (group !== undefined) entry.group = group;
	if (uploadSize(entry) > MAX_ENTRY_BYTES)
		throw new OfflineError('too_large', `an entry is at most ${MAX_ENTRY_BYTES} bytes encoded`);
	return entry;
}

/** The bytes the entry takes in an upload: its UTF-8 JSON, as the route receives it. */
export function uploadSize(entry: Entry): number {
	const { id, userId, method, body, createdAt } = entry;
	return new TextEncoder().encode(JSON.stringify({ id, userId, method, body, createdAt })).length;
}

export type EntryFilter = { group?: string; ids?: string[]; states?: EntryState[] };

export function matches(entry: Entry, f: EntryFilter): boolean {
	return (
		(f.group === undefined || entry.group === f.group) &&
		(f.ids === undefined || f.ids.includes(entry.id)) &&
		(f.states === undefined || f.states.includes(entry.state))
	);
}

/**
 * Deletes an acknowledged entry, committing `handler`'s operations in the same transaction. Resolves false, with
 * nothing committed, when the entry is already gone (acknowledged by another tab, or discarded in flight).
 */
export async function acknowledge(
	store: StoreInternals,
	entry: Entry,
	response: JsonValue,
	handler?: (tx: WriteTx, entry: Entry, response: JsonValue) => void
): Promise<boolean> {
	let gone = false;
	try {
		await store.writeWith(
			(tx) => handler?.(tx, entry, response),
			(tx) => {
				const key = tx.objectStore(OUTBOX_STORE).index('id').getKey(entry.id);
				key.onsuccess = () => {
					if (key.result !== undefined) tx.objectStore(OUTBOX_STORE).delete(key.result);
					else {
						gone = true;
						tx.abort();
					}
				};
			}
		);
		return true;
	} catch (e) {
		if (gone) return false;
		throw e;
	}
}

/** Rewrites one entry in place, keeping its sequence; resolves the new entry, or undefined when it is gone. */
export async function updateEntry(
	store: StoreInternals,
	id: string,
	change: (entry: Entry) => Entry
): Promise<Entry | undefined> {
	try {
		const tx = store.db.transaction(OUTBOX_STORE, 'readwrite', { durability: 'strict' });
		const finished = done(tx);
		let updated: Entry | undefined;
		const cursor = tx.objectStore(OUTBOX_STORE).index('id').openCursor(id);
		cursor.onsuccess = () => {
			const c = cursor.result;
			if (!c) return;
			updated = change(c.value as Entry);
			c.update(updated);
		};
		await finished;
		return updated;
	} catch (e) {
		throw classify(e);
	}
}
