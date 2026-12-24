import { SENTENCES } from '../sentences.js';

/** The local identity source's floor (go/identity/local MinPasswordLen); a Go test holds the two equal. */
export const MIN_PASSWORD_LENGTH = 16;
/** Its most (MaxPasswordLen), which counts bytes. */
const MAX_PASSWORD_BYTES = 1024;

export type PasswordProblem = { field: 'password' | 'confirm'; message: string };

/** Everything wrong with a new password and its confirmation, in the design system's fixed sentences. */
export function passwordProblems(
	password: string,
	confirm: string,
	minLength: number = MIN_PASSWORD_LENGTH
): PasswordProblem[] {
	const problems: PasswordProblem[] = [];
	// Characters (code points), as the API counts them; String.length counts an emoji twice.
	if ([...password].length < minLength) {
		problems.push({ field: 'password', message: `Use at least ${minLength} characters` });
	} else if (new TextEncoder().encode(password).length > MAX_PASSWORD_BYTES) {
		problems.push({ field: 'password', message: 'Use a shorter password' });
	}
	if (password !== confirm) {
		problems.push({ field: 'confirm', message: SENTENCES.passwordsDiffer });
	}
	return problems;
}

/** @deprecated Show every problem that `passwordProblems` gives; this is the first of them, or null. */
export function passwordProblem(
	password: string,
	confirm: string,
	minLength: number = MIN_PASSWORD_LENGTH
): PasswordProblem | null {
	return passwordProblems(password, confirm, minLength)[0] ?? null;
}
