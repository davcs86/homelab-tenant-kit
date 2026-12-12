import { Code, ConnectError } from '@connectrpc/connect';
import {
	BadRequestSchema,
	QuotaFailureSchema,
	RetryInfoSchema
} from './gen/google/rpc/error_details_pb.js';

/** An API refusal (Go's rpc.Refuse): its code, its stable error name, and the details it carries. */
export type Refusal = {
	code: Code;
	name: string;
	field?: string;
	retryAfterSeconds?: number;
	quota?: string;
};

/** The API's refusal in err: its code, its error name (the Connect message), and the first BadRequest field, RetryInfo delay (whole seconds, rounded up, at least 1) and QuotaFailure subject it carries. undefined when err is not a ConnectError. */
export function refusalOf(err: unknown): Refusal | undefined {
	if (!(err instanceof ConnectError)) return undefined;
	const refusal: Refusal = { code: err.code, name: err.rawMessage };
	const field = err.findDetails(BadRequestSchema).flatMap((d) => d.fieldViolations)[0];
	if (field) refusal.field = field.field;
	const delay = err.findDetails(RetryInfoSchema).find((d) => d.retryDelay)?.retryDelay;
	if (delay)
		refusal.retryAfterSeconds = Math.max(1, Number(delay.seconds) + (delay.nanos > 0 ? 1 : 0));
	const quota = err.findDetails(QuotaFailureSchema).flatMap((d) => d.violations)[0];
	if (quota) refusal.quota = quota.subject;
	return refusal;
}
