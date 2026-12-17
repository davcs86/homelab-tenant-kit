import { request } from './errors.js';
import { LEASE_STORE, withKit } from './identity.js';

export const LEASE_MS = 30_000;
export const RENEW_MS = 10_000;
const LEASE_KEY = 'drain';

export type Timers = {
	setTimeout: (fn: () => void, ms: number) => unknown;
	clearTimeout: (handle: unknown) => void;
};

export const defaultTimers: Timers = {
	setTimeout: (fn, ms) => globalThis.setTimeout(fn, ms),
	clearTimeout: (handle) => globalThis.clearTimeout(handle as number)
};

/** The right to drain an app's outbox: one holder per origin at a time. */
export interface Lease {
	readonly held: boolean;
	/** Takes the lease if it is free, or renews it; resolves whether this holder has it. Never rejects. */
	acquire(): Promise<boolean>;
	release(): Promise<void>;
}

export const channelName = (app: string) => `tk:${app}`;

export type BusMessage =
	| { type: 'changed'; userId: string }
	| { type: 'state'; userId: string; state: string; reloadNeeded: boolean }
	| { type: 'identity'; userId: string }
	| { type: 'released' }
	| { type: 'hello' };

function broadcast(app: string, message: BusMessage): void {
	try {
		if (typeof BroadcastChannel !== 'function') return;
		const channel = new BroadcastChannel(channelName(app));
		try {
			channel.postMessage(message);
		} finally {
			channel.close();
		}
	} catch {
		// Other tabs fall back to their next trigger.
	}
}

/** Tells every outbox of the app, in this tab and others, that a user's entries changed. */
/** Called after a commit: a broadcast failure must never fail the committed write. */
export function notifyChanged(app: string, userId: string): void {
	broadcast(app, { type: 'changed', userId });
}

/** Tells every outbox of the app, in this tab and others, whom the server just named as signed in. Never throws. */
export function announceIdentity(app: string, userId: string): void {
	broadcast(app, { type: 'identity', userId });
}

type LeaseOptions = { now: () => number; timers: Timers; onLost?: () => void };

/** `onLost` is called when a held lease row could not be renewed. */
export function createLease(app: string, opts: LeaseOptions): Lease {
	return navigator.locks ? webLock(`tk:${app}:drain`) : leaseRow(app, opts);
}

function webLock(name: string): Lease {
	let held = false;
	let wanted = false;
	let letGo: (() => void) | undefined;
	let finished: Promise<unknown> = Promise.resolve();
	let pending: Promise<boolean> | undefined;

	return {
		get held() {
			return held;
		},
		acquire() {
			wanted = true;
			if (held) return Promise.resolve(true);
			pending ??= new Promise<boolean>((resolve) => {
				finished = navigator.locks
					.request(name, { ifAvailable: true }, (lock) => {
						// A release while the request was pending: do not keep a lock nobody will free.
						if (!lock || !wanted) return resolve(false);
						held = true;
						resolve(true);
						return new Promise<void>((r) => (letGo = r));
					})
					.catch(() => resolve(false));
			}).finally(() => (pending = undefined));
			return pending;
		},
		async release() {
			wanted = false;
			held = false;
			letGo?.();
			letGo = undefined;
			await finished;
		}
	};
}

type LeaseRow = { owner: string; expiresAt: number };

function leaseRow(app: string, { now, timers, onLost }: LeaseOptions): Lease {
	const me = crypto.randomUUID();
	let held = false;
	// Bumped by release: a claim that resolves after it must not hold the lease.
	let generation = 0;
	let renewal: unknown;

	const claim = () =>
		withKit(
			app,
			'readwrite',
			async (s) => {
				const row = await request<LeaseRow | undefined>(s.get(LEASE_KEY));
				const t = now();
				if (row && row.owner !== me && row.expiresAt > t) return false;
				s.put({ owner: me, expiresAt: t + LEASE_MS } satisfies LeaseRow, LEASE_KEY);
				return true;
			},
			LEASE_STORE
		).catch(() => false);

	const drop = () =>
		withKit(
			app,
			'readwrite',
			async (s) => {
				const row = await request<LeaseRow | undefined>(s.get(LEASE_KEY));
				if (row?.owner === me) s.delete(LEASE_KEY);
			},
			LEASE_STORE
		).catch(() => undefined);

	const take = async (): Promise<boolean> => {
		const g = generation;
		const ok = await claim();
		if (g !== generation) {
			if (ok) await drop();
			return false;
		}
		held = ok;
		if (held && renewal === undefined)
			renewal = timers.setTimeout(() => {
				renewal = undefined;
				if (!held) return;
				return take().then((ok) => {
					if (!ok) onLost?.();
				});
			}, RENEW_MS);
		return held;
	};

	return {
		get held() {
			return held;
		},
		acquire: take,
		async release() {
			generation++;
			if (renewal !== undefined) timers.clearTimeout(renewal);
			renewal = undefined;
			if (!held) return;
			held = false;
			await drop();
		}
	};
}
