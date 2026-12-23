import { Code, ConnectError } from '@connectrpc/connect';
import { describe, expect, it } from 'vitest';
import { SENTENCES } from '../../tenant-kit-ui/src/lib/sentences.js';
import { createApiClient, toHttpError } from '../src/index.js';
import { BROKEN, nothingListens, readsThen } from './lost-answer.js';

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
				504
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

	describe('a call whose connection failed (KIT-67)', () => {
		const call = (baseUrl: string) =>
			createApiClient({ baseUrl, internalToken: 'x', appName: 'app' })
				.admin.setUserDisabled({ userId: 'u', disabled: true })
				.then(
					() => Promise.reject(new Error('the call was answered')),
					(err: unknown) => toHttpError(err)
				);

		it.each(Object.keys(BROKEN))('nobody can tell once the API has read it: %s', async (how) => {
			const { baseUrl, read } = await readsThen(BROKEN[how]);
			const http = await call(baseUrl);
			expect(read).toHaveLength(1);
			expect([http.status, http.body.message]).toEqual([504, SENTENCES.noAnswer]);
		});

		it('nothing was saved where nothing listens', async () => {
			const http = await call(await nothingListens());
			expect([http.status, http.body.message]).toEqual([503, SENTENCES.serverError]);
		});

		const failedFetch = (cause: unknown) =>
			new ConnectError(
				'fetch failed',
				Code.Unknown,
				undefined,
				undefined,
				new TypeError('fetch failed', { cause })
			);
		const coded = (code: string) => Object.assign(new Error('internal detail'), { code });

		it.each([
			'ECONNREFUSED',
			'ENOTFOUND',
			'EAI_AGAIN',
			'EHOSTUNREACH',
			'ENETUNREACH',
			'UND_ERR_CONNECT_TIMEOUT'
		])('%s is a connection that was never made', (code) => {
			expect(toHttpError(failedFetch(coded(code))).status).toBe(503);
		});

		it('a host with several addresses: Node reports the code of the first, whatever it is', () => {
			const all = new AggregateError([coded('EAFNOSUPPORT'), coded('ECONNREFUSED')]);
			expect(toHttpError(failedFetch(Object.assign(all, { code: 'EAFNOSUPPORT' }))).status).toBe(
				503
			);
		});
	});

	it('says that a key was used with other values, and nothing else a precondition refuses (KIT-61)', () => {
		const http = toHttpError(new ConnectError('idempotency_key_reused', Code.FailedPrecondition));
		expect([http.status, http.body.message]).toEqual([409, SENTENCES.alreadySaved]);
		const other = toHttpError(new ConnectError('item_archived', Code.FailedPrecondition));
		expect(other.body.message).toBe('That is not possible for this account');
	});
});
