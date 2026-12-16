import type { JsonValue } from '@bufbuild/protobuf';
import { acknowledge, updateEntry, uploadSize, type Entry } from './entries.js';
import { readIdentity, readPersistAnswer, writeIdentity, type Identity } from './identity.js';
import {
	channelName,
	createLease,
	defaultTimers,
	RENEW_MS,
	type BusMessage,
	type Timers
} from './lock.js';
import { internals, type Store, type WriteTx } from './store.js';

export type OutboxState = 'idle' | 'draining' | 'offline' | 'backing_off' | 'sign_in' | 'blocked';

export type OutboxStatus = {
	state: OutboxState;
	waiting: number;
	refused: number;
	stuck: number;
	persisted: boolean | null;
	reloadNeeded: boolean;
};

export type OutboxOptions = {
	app: string;
	store: Store;
	endpoint?: string;
	identityEndpoint?: string;
	fetch?: typeof fetch;
	now?: () => number;
	random?: () => number;
	timers?: Timers;
};

export interface Outbox {
	status: { subscribe(run: (s: OutboxStatus) => void): () => void };
	/** Listens to online, visibilitychange, enqueue notifications and the timer. */
	start(): void;
	stop(): void;
	/** One drain attempt now. Never rejects. */
	kick(): Promise<void>;
	retryStuck(id: string): Promise<void>;
	refreshIdentity(): Promise<Identity | undefined>;
	// eslint-disable-next-line @typescript-eslint/no-unused-vars -- the plan's signature, kept for callers
	onApplied<Res>(
		procedure: string,
		handler: (tx: WriteTx, entry: Entry, response: JsonValue) => void
	): void;
}

const MAX_ENTRIES = 50;
const MAX_BATCH_BYTES = 56_000;
const STUCK_AFTER = 5;
const BACKOFF_MS = 2_000;
const MAX_BACKOFF_MS = 300_000;
const JITTER = 0.2;
const POLL_MS = 2_000;
// `{"v":1,"entries":[]}`, the upload around its entries.
const ENVELOPE_BYTES = 20;

type Result = {
	id: string;
	result: 'applied' | 'duplicate' | 'refused' | 'retry' | 'server_error' | 'not_attempted';
	response?: JsonValue;
	refusal?: { name: string; field?: string };
	retryAfterSeconds?: number;
};

const RESULTS = new Set([
	'applied',
	'duplicate',
	'refused',
	'retry',
	'server_error',
	'not_attempted'
]);

const isRecord = (v: unknown): v is Record<string, unknown> =>
	typeof v === 'object' && v !== null && !Array.isArray(v);

function isResult(v: unknown, id: string): v is Result {
	if (!isRecord(v) || v.id !== id || typeof v.result !== 'string' || !RESULTS.has(v.result))
		return false;
	if (v.result === 'refused') {
		const r = v.refusal;
		if (!isRecord(r) || typeof r.name !== 'string') return false;
		if (r.field !== undefined && typeof r.field !== 'string') return false;
	}
	const after = v.retryAfterSeconds;
	return after === undefined || (typeof after === 'number' && after >= 0);
}

/** The results aligned with `batch`, all of them, or a prefix when `partial`; undefined off contract. */
function readResults(data: unknown, batch: Entry[], partial: boolean): Result[] | undefined {
	if (!isRecord(data) || !Array.isArray(data.results)) return undefined;
	const results: unknown[] = data.results;
	if (partial ? results.length > batch.length : results.length !== batch.length) return undefined;
	return results.every((r, i) => isResult(r, batch[i].id)) ? (results as Result[]) : undefined;
}

function isIdentity(v: unknown): v is Omit<Identity, 'fetchedAt'> {
	return (
		isRecord(v) &&
		typeof v.userId === 'string' &&
		typeof v.username === 'string' &&
		Array.isArray(v.permissions) &&
		v.permissions.every((p) => typeof p === 'string') &&
		(v.sessionExpiresAt === null || typeof v.sessionExpiresAt === 'string') &&
		typeof v.sliding === 'boolean'
	);
}

/** The head of the queue up to 50 entries and 56 000 bytes, skipping `refused`; `blocked` when a stuck entry leads. */
function nextBatch(queue: Entry[]): { batch: Entry[]; blocked: boolean } {
	const batch: Entry[] = [];
	let bytes = ENVELOPE_BYTES;
	for (const entry of queue) {
		if (entry.state === 'refused') continue;
		if (entry.state === 'stuck') return { batch, blocked: batch.length === 0 };
		const size = uploadSize(entry) + (batch.length > 0 ? 1 : 0);
		if (batch.length === MAX_ENTRIES || bytes + size > MAX_BATCH_BYTES) break;
		batch.push(entry);
		bytes += size;
	}
	return { batch, blocked: false };
}

const upload = (batch: Entry[]) =>
	JSON.stringify({
		v: 1,
		entries: batch.map(({ id, userId, method, body, createdAt }) => ({
			id,
			userId,
			method,
			body,
			createdAt
		}))
	});

type DrainState = Exclude<OutboxState, 'sign_in'>;
// How a batch ended: keep draining, or stop where the state now says.
type Outcome = 'continue' | 'stop';

/**
 * The drainer: uploads the store's waiting entries to the outbox route in sequence order, one batch in flight, from
 * the one tab that holds the drain lease. Entries leave the store only on `applied` or `duplicate`.
 */
export function createOutbox(opts: OutboxOptions): Outbox {
	const { app, store } = opts;
	const own = internals(store);
	const endpoint = opts.endpoint ?? '/offline/outbox';
	const identityEndpoint = opts.identityEndpoint ?? '/offline/identity';
	const send = opts.fetch ?? ((...args: Parameters<typeof fetch>) => fetch(...args));
	const now = opts.now ?? Date.now;
	const random = opts.random ?? Math.random;
	const timers = opts.timers ?? defaultTimers;
	const lease = createLease(app, { now, timers });
	const handlers = new Map<string, (tx: WriteTx, entry: Entry, response: JsonValue) => void>();

	let drainState: DrainState = 'idle';
	let leaderState: OutboxState | undefined;
	let signIn = false;
	let signInSince = 0;
	let reloadNeeded = false;
	let counts = { waiting: 0, refused: 0, stuck: 0 };
	let persisted: boolean | null = null;
	let failures = 0;

	let started = false;
	// Bumped by stop: a drain that outlives it schedules nothing.
	let generation = 0;
	let channel: BroadcastChannel | undefined;
	let backoff: unknown;
	let tick: unknown;
	let poll: unknown;

	const subscribers = new Set<(s: OutboxStatus) => void>();
	let last: OutboxStatus | undefined;

	const effective = (): OutboxState => {
		if (signIn) return 'sign_in';
		if (!lease.held && leaderState !== undefined) return leaderState;
		return drainState;
	};

	const publish = () => {
		const next: OutboxStatus = { state: effective(), ...counts, persisted, reloadNeeded };
		if (last && (Object.keys(next) as (keyof OutboxStatus)[]).every((k) => next[k] === last![k]))
			return;
		const stateChanged = last?.state !== next.state || last?.reloadNeeded !== next.reloadNeeded;
		last = next;
		for (const run of subscribers) run(next);
		if (stateChanged && lease.held)
			post({ type: 'state', userId: own.userId, state: next.state, reloadNeeded });
	};

	const post = (message: BusMessage) => channel?.postMessage(message);

	const setDrain = (s: DrainState) => {
		drainState = s;
		publish();
	};

	async function refreshCounts(): Promise<void> {
		try {
			const all = await store.entries();
			counts = { waiting: 0, refused: 0, stuck: 0 };
			for (const e of all) {
				if (e.userId !== own.userId) continue;
				counts[e.state]++;
			}
			if (persisted === null) persisted = (await readPersistAnswer(app))?.granted ?? null;
		} catch {
			// A store that cannot be read keeps its last counts.
		}
		publish();
	}

	const clearBackoff = () => {
		if (backoff !== undefined) timers.clearTimeout(backoff);
		backoff = undefined;
	};

	/** Ends a pass in `offline` or `backing_off`, with the next attempt on the timer. */
	function fail(state: 'offline' | 'backing_off', retryAfterSeconds = 0): Outcome {
		failures++;
		const base = Math.min(BACKOFF_MS * 2 ** (failures - 1), MAX_BACKOFF_MS);
		// Jitter only shortens the backoff; the server's retry-after is a floor.
		const wait = Math.max(base * (1 - JITTER * random()), retryAfterSeconds * 1000);
		clearBackoff();
		if (started) backoff = timers.setTimeout(() => kick(), Math.round(wait));
		setDrain(state);
		return 'stop';
	}

	function enterSignIn(): Outcome {
		if (!signIn) {
			signIn = true;
			signInSince = now();
		}
		clearBackoff();
		publish();
		return 'stop';
	}

	function leaveSignIn() {
		if (!signIn) return;
		signIn = false;
		drainState = 'idle';
		publish();
		void kick();
	}

	const bumpServerErrors = (id: string) =>
		updateEntry(own, id, (e) => {
			const serverErrors = e.serverErrors + 1;
			return { ...e, serverErrors, ...(serverErrors >= STUCK_AFTER ? { state: 'stuck' } : {}) };
		});

	/** Applies results in order; resolves what stopped them, if anything, and whether any entry moved on. */
	async function apply(
		results: Result[],
		batch: Entry[]
	): Promise<{ progress: boolean; stop?: Result; stuck?: boolean }> {
		let progress = false;
		for (const [i, r] of results.entries()) {
			const entry = batch[i];
			switch (r.result) {
				case 'applied':
				case 'duplicate':
					await acknowledge(own, entry, r.response ?? null, handlers.get(entry.method));
					progress = true;
					break;
				case 'refused':
					await updateEntry(own, entry.id, (e) => ({
						...e,
						state: 'refused',
						refusal: r.refusal,
						serverErrors: 0
					}));
					progress = true;
					break;
				case 'retry':
					await updateEntry(own, entry.id, (e) => ({
						...e,
						attempts: e.attempts + 1,
						serverErrors: 0
					}));
					return { progress, stop: r };
				case 'server_error': {
					const updated = await bumpServerErrors(entry.id);
					return { progress, stop: r, stuck: updated?.state === 'stuck' };
				}
				case 'not_attempted':
					return { progress, stop: r };
			}
		}
		return { progress };
	}

	async function sendBatch(batch: Entry[]): Promise<Outcome> {
		let res: Response;
		let data: unknown;
		try {
			res = await send(endpoint, {
				method: 'POST',
				credentials: 'same-origin',
				headers: { 'content-type': 'application/json', accept: 'application/json' },
				body: upload(batch)
			});
			data = await res.json().catch(() => undefined);
		} catch {
			return fail(navigator.onLine === false ? 'offline' : 'backing_off');
		}

		if (res.status === 401) {
			const partial = readResults(data, batch, true);
			try {
				if (partial) await apply(partial, batch);
			} finally {
				enterSignIn();
			}
			return 'stop';
		}
		if (res.status === 409 && isRecord(data)) {
			if (data.error === 'wrong_user') return enterSignIn();
			if (data.error === 'reload_needed') {
				reloadNeeded = true;
				return fail('backing_off');
			}
		}
		// The route cannot say which entry was malformed; the head carries it, so it can become stuck.
		if (res.status === 400) {
			const updated = await bumpServerErrors(batch[0].id);
			if (updated?.state === 'stuck') return stopBlocked();
			return fail('backing_off');
		}
		const results = res.status === 200 ? readResults(data, batch, false) : undefined;
		if (!results) return fail('backing_off');

		const { progress, stop, stuck } = await apply(results, batch);
		if (progress) failures = 0;
		if (!stop) return progress ? 'continue' : fail('backing_off');
		if (stuck) return stopBlocked();
		return fail('backing_off', stop.retryAfterSeconds);
	}

	function stopBlocked(): Outcome {
		clearBackoff();
		setDrain('blocked');
		return 'stop';
	}

	async function pass(gen: number): Promise<void> {
		if (signIn) return;
		clearBackoff();
		if (!(await lease.acquire())) {
			ensureTick();
			publish();
			return;
		}
		for (;;) {
			if (signIn || gen !== generation) return;
			const queue = (await store.entries()).filter((e) => e.userId === own.userId);
			const { batch, blocked } = nextBatch(queue);
			if (blocked) return void stopBlocked();
			if (batch.length === 0) return setDrain('idle');
			setDrain('draining');
			const outcome = await sendBatch(batch);
			post({ type: 'changed', userId: own.userId });
			await refreshCounts();
			if (outcome === 'stop' || gen !== generation) return;
			if (!(await lease.acquire())) return;
		}
	}

	let running: Promise<void> | undefined;
	let again = false;

	function kick(): Promise<void> {
		if (running) {
			again = true;
			return running;
		}
		const gen = generation;
		running = (async () => {
			try {
				do {
					again = false;
					try {
						await pass(gen);
					} catch (e) {
						// A closed or full store backs off like the network; anything else is also logged.
						if (!(e instanceof Error && e.name === 'OfflineError')) console.error(e);
						fail('backing_off');
					}
				} while (again && drainState === 'idle' && !signIn);
			} finally {
				running = undefined;
				await refreshCounts();
			}
		})();
		return running;
	}

	function ensureTick() {
		if (!started || tick !== undefined) return;
		tick = timers.setTimeout(() => {
			tick = undefined;
			if (!lease.held) return kick();
		}, RENEW_MS);
	}

	function schedulePoll() {
		poll = timers.setTimeout(async () => {
			await refreshCounts();
			if (signIn) {
				const identity = await readIdentity(app).catch(() => undefined);
				if (identity?.userId === own.userId && Date.parse(identity.fetchedAt) >= signInSince)
					leaveSignIn();
			} else if (lease.held && drainState === 'idle' && counts.waiting > 0) void kick();
			if (started) schedulePoll();
		}, POLL_MS);
	}

	const onMessage = (event: MessageEvent<BusMessage>) => {
		const m = event.data;
		switch (m.type) {
			case 'changed':
				if (m.userId !== own.userId) return;
				if (lease.held && (drainState === 'idle' || drainState === 'blocked')) void kick();
				else void refreshCounts();
				return;
			case 'state':
				if (m.userId !== own.userId || lease.held) return;
				leaderState = m.state as OutboxState;
				reloadNeeded ||= m.reloadNeeded;
				return publish();
			case 'identity':
				if (m.userId === own.userId) leaveSignIn();
				return;
			case 'released':
				if (!lease.held) void kick();
				return;
			case 'hello':
				if (lease.held)
					post({ type: 'state', userId: own.userId, state: effective(), reloadNeeded });
				return;
		}
	};

	const onOnline = () => void kick();
	const onVisible = () => {
		if (document.visibilityState === 'visible') void kick();
	};

	return {
		status: {
			subscribe(run) {
				subscribers.add(run);
				run(last ?? { state: effective(), ...counts, persisted, reloadNeeded });
				return () => void subscribers.delete(run);
			}
		},

		start() {
			if (started) return;
			started = true;
			generation++;
			window.addEventListener('online', onOnline);
			document.addEventListener('visibilitychange', onVisible);
			if (typeof BroadcastChannel === 'function') {
				channel = new BroadcastChannel(channelName(app));
				channel.onmessage = onMessage;
				post({ type: 'hello' });
			} else schedulePoll();
			void kick();
		},

		stop() {
			generation++;
			started = false;
			window.removeEventListener('online', onOnline);
			document.removeEventListener('visibilitychange', onVisible);
			clearBackoff();
			for (const t of [tick, poll]) if (t !== undefined) timers.clearTimeout(t);
			tick = poll = undefined;
			const closing = channel;
			channel = undefined;
			if (closing) closing.onmessage = null;
			const wasLeader = lease.held;
			void lease.release().finally(() => {
				if (wasLeader) closing?.postMessage({ type: 'released' } satisfies BusMessage);
				closing?.close();
			});
		},

		kick,

		async retryStuck(id) {
			await updateEntry(own, id, (e) =>
				e.state === 'stuck' ? { ...e, state: 'waiting', serverErrors: 0 } : e
			).catch(() => undefined);
			post({ type: 'changed', userId: own.userId });
			if (drainState === 'blocked') drainState = 'idle';
			await kick();
		},

		async refreshIdentity() {
			let res: Response;
			let data: unknown;
			try {
				res = await send(identityEndpoint, {
					credentials: 'same-origin',
					headers: { accept: 'application/json' }
				});
				data = await res.json().catch(() => undefined);
			} catch {
				return undefined;
			}
			if (res.status === 401) {
				enterSignIn();
				return undefined;
			}
			if (res.status !== 200 || !isIdentity(data)) return undefined;
			const identity: Identity = {
				userId: data.userId,
				username: data.username,
				permissions: data.permissions,
				sessionExpiresAt: data.sessionExpiresAt,
				sliding: data.sliding,
				fetchedAt: new Date(now()).toISOString()
			};
			await writeIdentity(app, identity).catch(() => undefined);
			if (identity.userId === own.userId) {
				post({ type: 'identity', userId: identity.userId });
				leaveSignIn();
			}
			return identity;
		},

		onApplied(procedure, handler) {
			handlers.set(procedure, handler);
		}
	};
}
