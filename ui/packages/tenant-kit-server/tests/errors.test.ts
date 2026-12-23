import { Code, ConnectError } from '@connectrpc/connect';
import { describe, expect, it } from 'vitest';
import { SENTENCES } from '../../tenant-kit-ui/src/lib/sentences.js';
import { toHttpError } from '../src/index.js';

describe('toHttpError', () => {
	it('toHttpError never forwards an internal message', () => {
		const cases: [unknown, number][] = [
			[new ConnectError('internal detail', Code.PermissionDenied), 403],
			[new ConnectError('internal detail', Code.Unauthenticated), 401],
			[new ConnectError('internal detail', Code.ResourceExhausted), 429],
			[new ConnectError('internal detail', Code.InvalidArgument), 400],
			[new ConnectError('internal detail', Code.Unavailable), 503],
			[new ConnectError('internal detail', Code.DeadlineExceeded), 504],
			[
				new ConnectError('internal detail', Code.Unknown, undefined, undefined, new TypeError('x')),
				503
			],
			[new ConnectError('internal detail', Code.Internal), 500],
			[new ConnectError('internal detail', Code.NotFound), 404],
			[new ConnectError('internal detail', Code.AlreadyExists), 409],
			[new ConnectError('internal detail', Code.FailedPrecondition), 409],
			[new ConnectError('internal detail', Code.Aborted), 423],
			[new TypeError('internal detail'), 500]
		];
		for (const [err, status] of cases) {
			const http = toHttpError(err);
			expect(http.status).toBe(status);
			expect(JSON.stringify(http.body)).not.toContain('internal detail');
		}
	});

	// This package does not depend on the UI package, so its copies of the fixed sentences are held equal here.
	it('words an event as SENTENCES of tenant-kit-ui does (KIT-11)', () => {
		const said = (code: Code) =>
			toHttpError(new ConnectError('internal detail', code)).body.message;
		expect(said(Code.ResourceExhausted)).toBe(SENTENCES.tooManyAttempts);
		// A time limit: the API may have done it all the same (KIT-67).
		expect(said(Code.DeadlineExceeded)).toBe(SENTENCES.noAnswer);
		for (const code of [Code.Unavailable, Code.Internal, Code.Aborted]) {
			expect(said(code), Code[code]).toBe(SENTENCES.serverError);
		}
	});

	it('says that a key was used with other values, and nothing else a precondition refuses (KIT-61)', () => {
		const http = toHttpError(new ConnectError('idempotency_key_reused', Code.FailedPrecondition));
		expect([http.status, http.body.message]).toEqual([409, SENTENCES.alreadySaved]);
		const other = toHttpError(new ConnectError('item_archived', Code.FailedPrecondition));
		expect(other.body.message).toBe('That is not possible for this account');
	});
});
