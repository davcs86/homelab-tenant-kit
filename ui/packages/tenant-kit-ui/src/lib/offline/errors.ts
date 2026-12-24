export type OfflineErrorCode = 'storage_unavailable' | 'too_large' | 'schema';

/**
 * Why storage_unavailable: a newer version in another tab closed the store, a sign-out in another tab deleted it, the
 * device is full, or the browser gives no storage.
 */
export type OfflineErrorReason = 'updated' | 'signed_out' | 'full' | 'blocked';

export class OfflineError extends Error {
	readonly code: OfflineErrorCode;
	readonly reason?: OfflineErrorReason;

	constructor(
		code: OfflineErrorCode,
		message: string,
		options?: { cause?: unknown; reason?: OfflineErrorReason }
	) {
		super(message, options);
		this.name = 'OfflineError';
		this.code = code;
		this.reason = options?.reason;
	}
}

// Names a browser gives a database it cannot use: full disk, private mode, blocked storage, a closed connection.
const UNAVAILABLE = new Set([
	'QuotaExceededError',
	'UnknownError',
	'InvalidStateError',
	'SecurityError',
	'AbortError',
	'NotAllowedError'
]);

/** What a caller sees of an IndexedDB failure: an OfflineError, or the error itself when it is a programming error. */
export function classify(error: unknown): unknown {
	if (error instanceof OfflineError) return error;
	const name = error instanceof DOMException ? error.name : undefined;
	if (name === 'VersionError' || name === 'NotFoundError')
		return new OfflineError(
			'schema',
			`the local database does not match the declared schema (${name})`,
			{
				cause: error
			}
		);
	if (name && UNAVAILABLE.has(name))
		return new OfflineError('storage_unavailable', "this device's storage refused the request", {
			cause: error,
			reason: name === 'QuotaExceededError' ? 'full' : 'blocked'
		});
	return error;
}

export const request = <T>(r: IDBRequest<T>): Promise<T> =>
	new Promise((resolve, reject) => {
		r.onsuccess = () => resolve(r.result);
		r.onerror = () => reject(classify(r.error));
	});

export const done = (tx: IDBTransaction): Promise<void> =>
	new Promise((resolve, reject) => {
		tx.oncomplete = () => resolve();
		tx.onabort = () => reject(classify(tx.error ?? new DOMException('aborted', 'AbortError')));
	});

const APP = /^[a-z0-9][a-z0-9-]*$/;

/** The app name is a database-name component: the tenant-name shape keeps names from colliding. */
export function assertApp(app: string): void {
	if (!APP.test(app)) throw new OfflineError('schema', `app must match ${APP}`);
}
