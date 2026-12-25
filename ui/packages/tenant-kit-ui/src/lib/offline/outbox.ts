import type { JsonValue } from '@bufbuild/protobuf';
import { acknowledge, updateEntry, uploadSize, type Entry } from './entries.js';
import {
	readIdentity,
	readPersistAnswer,
	signOutMark,
	writeIdentity,
	type Identity
} from './identity.js';
import {
	channelName,
	createLease,
	defaultTimers,
	RENEW_MS,
	type BusMessage,
	type Timers
} from './lock.js';
import { syncRows } from './rows.js';
import { internals, type Store, type WriteTx } from './store.js';

export type OutboxState = 'idle' | 'draining' | 'offline' | 'backing_off' | 'sign_in' | 'blocked';

/** What the app keeps on this device alone with no entry in the outbox to send it, such as a recording not uploaded. */
export type Unsent = {
	count: number;
	/** What it is, as the sync sheet says it, and the link to the screen that sends or deletes it. */
	sentence: string;
	href: string;
	link: string;
};

export type OutboxStatus = {
	state: OutboxState;
	waiting: number;
	refused: number;
	stuck: number;
	/** The same three as rows of the sync sheet: entries that share a group, a state and a refusal count once. */
	waitingRows?: number;
	refusedRows?: number;
	stuckRows?: number;
	persisted: boolean | null;
	reloadNeeded: boolean;
	/** The app's own; the kit's layout adds it, the outbox does not know of it. */
	unsent?: Unsent;
	/**
	 * Not everything on this device is counted yet, so nothing says "Synced": the store has not said what waits, or the
	 * app, which the layout asks, what is its own.
	 */
	counting?: boolean;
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
	/** The store was opened from the identity cached on the device: the server is asked who is signed in. */
	cached?: boolean;
	/**
	 * Called once when the server says the session is another person's: the outbox has ended, sends nothing ever
	 * again, and the store's handle is closed. userId is that person when the server named them.
	 */
	onOtherUser?: (userId?: string) => void;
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
const UPLOAD_TIMEOUT_MS = 120_000;
const IDENTITY_TIMEOUT_MS = 15_000;
// The largest delay setTimeout holds; a longer one fires at once.
const MAX_DELAY_MS = 2 ** 31 - 1;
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

function countOf(entries: Entry[]) {
	const counts = { waiting: 0, refused: 0, stuck: 0, waitingRows: 0, refusedRows: 0, stuckRows: 0 };
	for (const row of syncRows(entries)) {
		const { state } = row.entries[0];
		counts[state] += row.entries.length;
		counts[`${state}Rows`]++;
	}
	return counts;
}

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
	const lease = createLease(app, { now, timers, onLost: () => ensureTick() });
	const handlers = new Map<string, (tx: WriteTx, entry: Entry, response: JsonValue) => void>();

	let drainState: DrainState = 'idle';
	let leaderState: OutboxState | undefined;
	let signIn = false;
	let signInSince = 0;
	// Counts the times sign_in was entered: an identity asked for before the last one cannot end it.
	let signIns = 0;
	let reloadNeeded = false;
	let counts = countOf([]);
	let counted = false;
	let persisted: boolean | null = null;
	let failures = 0;
	// No server answer has named this store's user yet: start, online and visible ask.
	let unconfirmed = opts.cached === true;
	// Set when the session proved another person's: nothing starts this outbox again.
	let ended = false;
	// An end that came while stopped: it happens at the next start, never for an outbox left stopped.
	let pendingEnd: { userId?: string } | undefined;
	let asking: Promise<unknown> | undefined;
	// The identity record the poll last asked the server about.
	let askedFor: string | undefined;

	let started = false;
	// Set by stop, cleared by start: a stopped outbox takes no lease and sends nothing.
	let stopped = false;
	// Bumped by start and stop: a pass from an earlier generation ends at its next check.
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

	const statusNow = (): OutboxStatus => ({
		state: effective(),
		...counts,
		persisted,
		reloadNeeded,
		counting: counted ? undefined : true
	});

	const publish = () => {
		const next = statusNow();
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
			counts = countOf((await store.entries()).filter((e) => e.userId === own.userId));
			counted = true;
			if (persisted === null) persisted = (await readPersistAnswer(app))?.granted ?? null;
		} catch {
			// A store that cannot be read keeps its last counts.
		}
		publish();
	}

	const later = (fn: () => unknown, ms: number) =>
		timers.setTimeout(fn, Math.min(Math.max(0, Math.round(ms)), MAX_DELAY_MS));

	/** `send`, aborted after `ms` by the injected timers; resolves the response and its JSON body, if any. */
	async function call(
		url: string,
		init: RequestInit,
		ms: number
	): Promise<{ res: Response; data: unknown }> {
		const controller = new AbortController();
		const aborted = new Promise<never>((_, reject) =>
			controller.signal.addEventListener('abort', () => reject(controller.signal.reason), {
				once: true
			})
		);
		aborted.catch(() => undefined);
		const timer = later(
			() => controller.abort(new DOMException('the request timed out', 'TimeoutError')),
			ms
		);
		try {
			const res = await Promise.race([send(url, { ...init, signal: controller.signal }), aborted]);
			const data = await Promise.race([res.json().catch(() => undefined), aborted]);
			return { res, data };
		} finally {
			timers.clearTimeout(timer);
		}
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
		if (started) backoff = later(() => kick(), wait);
		setDrain(state);
		return 'stop';
	}

	function enterSignIn(): Outcome {
		if (!signIn) {
			signIn = true;
			signInSince = now();
			signIns++;
		}
		clearBackoff();
		publish();
		// Another tab, signed in, may drain; this one cannot.
		if (lease.held) void lease.release().finally(() => post({ type: 'released' }));
		return 'stop';
	}

	/** The session is another person's: this outbox ends, its entries kept for their own user. */
	function end(userId?: string) {
		if (ended) return;
		if (stopped) {
			pendingEnd = { userId };
			enterSignIn();
			return;
		}
		ended = true;
		outbox.stop();
		enterSignIn();
		// No write through this handle may reach the first person's database any more.
		own.db.close();
		opts.onOtherUser?.(userId);
	}

	/** Asks who is signed in while that is in doubt, one request at a time. */
	function ask() {
		if (ended || !(signIn || unconfirmed)) return;
		asking ??= outbox.refreshIdentity().finally(() => (asking = undefined));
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
				case 'duplicate': {
					const handler = handlers.get(entry.method);
					let failure: { error: unknown } | undefined;
					const guarded =
						handler &&
						(async (tx: WriteTx, e: Entry, response: JsonValue) => {
							try {
								await handler(tx, e, response);
							} catch (error) {
								failure = { error };
								throw error;
							}
						});
					try {
						await acknowledge(own, entry, r.response ?? null, guarded);
					} catch (error) {
						if (!failure) throw error;
						console.error(`onApplied handler for ${entry.method} failed`, failure.error);
						const updated = await bumpServerErrors(entry.id);
						return {
							progress,
							stop: { id: entry.id, result: 'server_error' },
							stuck: updated?.state === 'stuck'
						};
					}
					progress = true;
					break;
				}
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
			({ res, data } = await call(
				endpoint,
				{
					method: 'POST',
					credentials: 'same-origin',
					headers: { 'content-type': 'application/json', accept: 'application/json' },
					body: upload(batch)
				},
				UPLOAD_TIMEOUT_MS
			));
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
			if (data.error === 'wrong_user') {
				end();
				return 'stop';
			}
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
		if (signIn || stopped || gen !== generation) return;
		clearBackoff();
		const led = lease.held;
		if (!(await lease.acquire())) {
			ensureTick();
			publish();
			return;
		}
		// A new leader's state replaces the one the other tabs mirror.
		if (!led) {
			leaderState = undefined;
			post({ type: 'state', userId: own.userId, state: effective(), reloadNeeded });
		}
		for (;;) {
			if (signIn || gen !== generation) return;
			const queue = (await store.entries()).filter((e) => e.userId === own.userId);
			const { batch, blocked } = nextBatch(queue);
			if (blocked) return void stopBlocked();
			if (batch.length === 0) return setDrain('idle');
			setDrain('draining');
			// This upload answers every wakeup so far; one heard while it is in flight forces another pass.
			forced = false;
			const outcome = await sendBatch(batch);
			post({ type: 'changed', userId: own.userId });
			await refreshCounts();
			if (outcome === 'stop' || gen !== generation) return;
			if (!(await lease.acquire())) return;
		}
	}

	let running: Promise<void> | undefined;
	let again = false;
	let forced = false;

	async function drainLoop(): Promise<void> {
		let ran = false;
		while (again) {
			again = false;
			if (stopped) return;
			// Only an enqueue heard during a pass that ended in a backoff waits for the timer.
			if (ran && !forced && (drainState === 'backing_off' || drainState === 'offline')) return;
			ran = true;
			try {
				await pass(generation);
			} catch (e) {
				// A closed or full store backs off like the network; anything else is also logged.
				if (!(e instanceof Error && e.name === 'OfflineError')) console.error(e);
				fail('backing_off');
			}
			await refreshCounts();
		}
	}

	/** `force` is false only for an enqueue's wakeup, which a backoff outlasts. */
	function kick(force = true): Promise<void> {
		if (stopped) return Promise.resolve();
		again = true;
		forced ||= force;
		running ??= drainLoop().finally(() => {
			running = undefined;
			// A wakeup between the loop's last check and here.
			if (again && !stopped) void kick(forced);
		});
		return running;
	}

	/** While this tab does not hold the lease, retries it every 10 s when entries wait. */
	function ensureTick() {
		if (!started || tick !== undefined || lease.held) return;
		tick = later(async () => {
			tick = undefined;
			if (lease.held) return;
			if (counts.waiting > 0) await kick();
			ensureTick();
		}, RENEW_MS);
	}

	function schedulePoll() {
		poll = later(async () => {
			await refreshCounts();
			const identity = await readIdentity(app).catch(() => undefined);
			// A record another tab wrote, of another person or since this tab's 401, is a hint: the server is asked.
			const news =
				identity !== undefined &&
				identity.fetchedAt !== askedFor &&
				(identity.userId !== own.userId ||
					(signIn && Date.parse(identity.fetchedAt) >= signInSince));
			if (news) {
				askedFor = identity.fetchedAt;
				void outbox.refreshIdentity();
			} else if (!signIn && lease.held && drainState === 'idle' && counts.waiting > 0) void kick();
			if (started) schedulePoll();
		}, POLL_MS);
	}

	const onMessage = (event: MessageEvent<BusMessage>) => {
		const m = event.data;
		switch (m.type) {
			case 'changed':
				if (m.userId !== own.userId) return;
				// During a backoff the timer drains; during a pass, the kick makes it run again.
				if (lease.held && drainState !== 'backing_off' && drainState !== 'offline')
					void kick(false);
				else void refreshCounts();
				return;
			case 'state':
				if (m.userId !== own.userId || lease.held) return;
				leaderState = m.state as OutboxState;
				reloadNeeded ||= m.reloadNeeded;
				return publish();
			case 'identity':
				// An announcement is a hint: only the server's own answer ends sign_in, or this outbox.
				if (m.userId === own.userId) ask();
				else void outbox.refreshIdentity();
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

	const onOnline = () => {
		ask();
		void kick();
	};
	const onVisible = () => {
		if (document.visibilityState === 'visible') onOnline();
	};

	const outbox: Outbox = {
		status: {
			subscribe(run) {
				subscribers.add(run);
				run(last ?? statusNow());
				return () => void subscribers.delete(run);
			}
		},

		start() {
			if (started || ended) return;
			started = true;
			stopped = false;
			generation++;
			window.addEventListener('online', onOnline);
			document.addEventListener('visibilitychange', onVisible);
			if (typeof BroadcastChannel === 'function') {
				channel = new BroadcastChannel(channelName(app));
				channel.onmessage = onMessage;
				post({ type: 'hello' });
			} else schedulePoll();
			if (pendingEnd) return end(pendingEnd.userId);
			ask();
			void kick();
		},

		stop() {
			generation++;
			started = false;
			stopped = true;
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

		kick: () => kick(),

		async retryStuck(id) {
			await updateEntry(own, id, (e) =>
				e.state === 'stuck' ? { ...e, state: 'waiting', serverErrors: 0 } : e
			).catch(() => undefined);
			if (stopped) return;
			post({ type: 'changed', userId: own.userId });
			if (drainState === 'blocked') drainState = 'idle';
			await kick();
		},

		async refreshIdentity() {
			const asked = signIns;
			const mark = signOutMark(app);
			let res: Response;
			let data: unknown;
			try {
				({ res, data } = await call(
					identityEndpoint,
					{ credentials: 'same-origin', headers: { accept: 'application/json' } },
					IDENTITY_TIMEOUT_MS
				));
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
			try {
				await writeIdentity(app, identity, mark);
			} catch {
				return undefined;
			}
			// Signed out since: the answer is from before it.
			if (signOutMark(app) !== null) return undefined;
			// Another person's session: this store's entries wait for their own user, in their own database.
			if (identity.userId !== own.userId) end(identity.userId);
			else if (asked === signIns) {
				unconfirmed = false;
				post({ type: 'identity', userId: identity.userId });
				leaveSignIn();
			}
			return identity;
		},

		onApplied(procedure, handler) {
			handlers.set(procedure, handler);
		}
	};
	return outbox;
}
