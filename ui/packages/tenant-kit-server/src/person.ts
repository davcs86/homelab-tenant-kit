import { createHmac, randomBytes, timingSafeEqual } from 'node:crypto';

/** The query parameter in which tenant-kit-ui sends the mark with an action. */
export const PERSON_PARAM = 'tk-person';
const SALT_BYTES = 12;
const MAC_BYTES = 16;

export type PersonMarks = {
	/** An opaque value for the person with this id, another one each time, so a log line with it names nobody. */
	mark(userId: string): string;
	/** Whether `mark` was made for the person with this id. */
	is(mark: string, userId: string): boolean;
};

export function personMarks(secret: string): PersonMarks {
	const key = createHmac('sha256', secret).update('tenantkit person mark v1').digest();
	const mac = (salt: Uint8Array, userId: string) =>
		createHmac('sha256', key).update(salt).update(userId).digest().subarray(0, MAC_BYTES);
	return {
		mark(userId) {
			const salt = randomBytes(SALT_BYTES);
			return Buffer.concat([salt, mac(salt, userId)]).toString('base64url');
		},
		is(mark, userId) {
			const bytes = Buffer.from(mark, 'base64url');
			if (bytes.length !== SALT_BYTES + MAC_BYTES) return false;
			return timingSafeEqual(
				bytes.subarray(SALT_BYTES),
				mac(bytes.subarray(0, SALT_BYTES), userId)
			);
		}
	};
}
