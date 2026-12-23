import type { SubmitFunction } from '$app/forms';
import { page } from '$app/state';
import { failedSave, loadAgain, once, saveFailure, stillAt, toast } from '@hom3lab/tenant-kit-ui';

/** The record list's open sheet: the form page's href, its title and its loaded data (page.state.record). */
export type OpenRecord = { href: string; title: string; data: Record<string, unknown> };

export const openRecord = (): OpenRecord | undefined =>
	(page.state as { record?: OpenRecord } | undefined)?.record;

/**
 * The submit function of a record form page. In the list's sheet a save closes it, refreshes the list and toasts
 * message; a refusal stays in the sheet; a failure keeps the sheet and every value, with the sheet's alert
 * (failedSave), and so does a session that has ended. As a page, SvelteKit applies the answer, and message is
 * toasted after a redirect. A second tap sends nothing (once). Somebody who has left the form before the answer
 * stays where they are, and a toast says what became of it (stillAt).
 */
export function savedInSheet(message: string): SubmitFunction {
	return once(({ formElement }) => {
		const online = navigator.onLine;
		const here = stillAt(formElement);
		return async ({ result, update }) => {
			const failure = saveFailure(result, online);
			if (!(await here())) {
				// once's update moves nobody, and says itself what did not work.
				if (!failure && result.type !== 'failure') toast(message);
				await update();
				return;
			}
			if (failure) {
				failedSave(failure);
				return;
			}
			if (!openRecord() || result.type === 'failure') {
				await update({ reset: false, navigate: !openRecord() });
				if (result.type === 'redirect') toast(message);
				return;
			}
			history.back();
			for (let i = 0; i < 100 && openRecord(); i++) await new Promise((r) => setTimeout(r, 20));
			loadAgain();
			toast(message);
		};
	});
}
