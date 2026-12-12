import { readFileSync } from 'node:fs';
import { create, toBinary, type DescMessage, type MessageInitShape } from '@bufbuild/protobuf';
import { Code, ConnectError } from '@connectrpc/connect';
import { errorFromJson } from '@connectrpc/connect/protocol-connect';
import { describe, expect, it } from 'vitest';
import { BadRequestSchema, QuotaFailureSchema, refusalOf, RetryInfoSchema } from '../src/index.js';

// A detail as it arrives from the wire: the type name and the encoded message.
const detail = <Desc extends DescMessage>(desc: Desc, init: MessageInitShape<Desc>) => ({
	type: desc.typeName,
	value: toBinary(desc, create(desc, init))
});

const refused = (code: Code, name: string, ...details: ReturnType<typeof detail>[]) => {
	const err = new ConnectError(name, code);
	err.details.push(...details);
	return err;
};

const retryAfter = (seconds: bigint, nanos: number) =>
	refusalOf(
		refused(Code.Unavailable, 'busy', detail(RetryInfoSchema, { retryDelay: { seconds, nanos } }))
	)?.retryAfterSeconds;

describe('refusalOf', () => {
	it('reads the code and the error name, without the code prefix', () => {
		const err = refused(Code.FailedPrecondition, 'report_locked');
		expect(err.message).toBe('[failed_precondition] report_locked');
		expect(refusalOf(err)).toEqual({ code: Code.FailedPrecondition, name: 'report_locked' });
	});

	it('reads the first BadRequest field', () => {
		const err = refused(
			Code.InvalidArgument,
			'title_taken',
			detail(BadRequestSchema, {
				fieldViolations: [
					{ field: 'title', description: 'title_taken' },
					{ field: 'body', description: 'title_taken' }
				]
			}),
			detail(BadRequestSchema, { fieldViolations: [{ field: 'other' }] })
		);
		expect(refusalOf(err)).toEqual({
			code: Code.InvalidArgument,
			name: 'title_taken',
			field: 'title'
		});
	});

	it('reads the RetryInfo delay in whole seconds', () => {
		const err = refused(
			Code.Unavailable,
			'busy',
			detail(RetryInfoSchema, { retryDelay: { seconds: 30n } })
		);
		expect(refusalOf(err)).toEqual({ code: Code.Unavailable, name: 'busy', retryAfterSeconds: 30 });
	});

	it('rounds the delay up, to at least one second', () => {
		expect(retryAfter(1n, 500_000_000)).toBe(2);
		expect(retryAfter(2n, 1)).toBe(3);
		expect(retryAfter(2n, 0)).toBe(2);
		expect(retryAfter(0n, 1)).toBe(1);
		expect(retryAfter(0n, 0)).toBe(1);
	});

	it('reads the first QuotaFailure subject', () => {
		const err = refused(
			Code.ResourceExhausted,
			'too_many_reports',
			detail(QuotaFailureSchema, {
				violations: [{ subject: 'user:u1' }, { subject: 'user:u2' }]
			})
		);
		expect(refusalOf(err)).toEqual({
			code: Code.ResourceExhausted,
			name: 'too_many_reports',
			quota: 'user:u1'
		});
	});

	it('leaves out what the refusal does not carry', () => {
		const err = refused(
			Code.InvalidArgument,
			'bad',
			detail(BadRequestSchema, {}),
			detail(RetryInfoSchema, {}),
			detail(QuotaFailureSchema, {})
		);
		expect(refusalOf(err)).toEqual({ code: Code.InvalidArgument, name: 'bad' });
	});

	it('is undefined for an error that is not a ConnectError', () => {
		expect(refusalOf(new Error('upload_limit'))).toBeUndefined();
		expect(refusalOf('upload_limit')).toBeUndefined();
		expect(refusalOf(undefined)).toBeUndefined();
	});

	// testdata/refusal-wire.json is the body go/rpc's Refuse sends; its test holds the file to it.
	it('reads the Go API refusal from the wire', () => {
		const body = JSON.parse(
			readFileSync(new URL('../../../../testdata/refusal-wire.json', import.meta.url), 'utf8')
		);
		const err = errorFromJson(body, undefined, new ConnectError('unparsable', Code.Internal));
		expect(refusalOf(err)).toEqual({
			code: Code.ResourceExhausted,
			name: 'upload_limit',
			field: 'file',
			retryAfterSeconds: 2,
			quota: 'user:u1'
		});
	});
});
