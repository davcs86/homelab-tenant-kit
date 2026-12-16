import { createCipheriv, createDecipheriv, hkdfSync, randomBytes } from 'node:crypto';

// Each context seals under its own derived key and associated data: a value sealed for one never opens as the other.
const CONTEXTS = {
	transaction: { info: 'tenantkit oidc transaction v1', aad: Buffer.from('tenantkit_oidc') },
	claims: { info: 'tenantkit oidc claims v1', aad: Buffer.from('tenantkit_oidc_claims') }
} as const;
/** What a sealed value is: the sign-in's transaction cookie, or a tenant purpose's claims cookie. */
export type SealContext = keyof typeof CONTEXTS;
const IV_BYTES = 12;
const TAG_BYTES = 16;
/** The shortest seal key accepted: a generated secret of at least 32 characters. */
export const MIN_SEAL_KEY_LENGTH = 32;

function key(sealKey: string, context: SealContext): Buffer {
	return Buffer.from(hkdfSync('sha256', sealKey, '', CONTEXTS[context].info, 32));
}

/** Encrypts and authenticates `payload` (AES-256-GCM) under a key derived from `sealKey` for `context`. */
export function seal(
	sealKey: string,
	payload: unknown,
	context: SealContext = 'transaction'
): string {
	const iv = randomBytes(IV_BYTES);
	const cipher = createCipheriv('aes-256-gcm', key(sealKey, context), iv);
	cipher.setAAD(CONTEXTS[context].aad);
	const body = Buffer.concat([cipher.update(JSON.stringify(payload), 'utf8'), cipher.final()]);
	return Buffer.concat([iv, body, cipher.getAuthTag()]).toString('base64url');
}

/** The sealed payload, or null for any value this key did not seal unchanged for `context`. */
export function unseal(
	sealKey: string,
	value: string | undefined,
	context: SealContext = 'transaction'
): unknown {
	if (!value || value.length > 4096 || !/^[A-Za-z0-9_-]+$/.test(value)) return null;
	const raw = Buffer.from(value, 'base64url');
	if (raw.length <= IV_BYTES + TAG_BYTES) return null;
	try {
		const decipher = createDecipheriv(
			'aes-256-gcm',
			key(sealKey, context),
			raw.subarray(0, IV_BYTES)
		);
		decipher.setAAD(CONTEXTS[context].aad);
		decipher.setAuthTag(raw.subarray(raw.length - TAG_BYTES));
		const plain = Buffer.concat([
			decipher.update(raw.subarray(IV_BYTES, raw.length - TAG_BYTES)),
			decipher.final()
		]);
		return JSON.parse(plain.toString('utf8')) as unknown;
	} catch {
		return null;
	}
}
