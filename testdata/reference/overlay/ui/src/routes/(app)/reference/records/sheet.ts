import type { SubmitFunction } from '$app/forms';
import { invalidateAll } from '$app/navigation';
import { page } from '$app/state';
import { failedSave, once, toast } from '@hom3lab/tenant-kit-ui';

/** The record list's open sheet: the form page's href, its title and its loaded data (page.state.record). */
export type OpenRecord = { href: string; title: string; data: Record<string, unknown> };

export const openRecord = (): OpenRecord | undefined =>
	(page.state as { record?: OpenRecord } | undefined)?.record;

// The design system's sentence for a write the server did not make (DESIGN §8.2), as the kit's savedAs words it.
const SERVER_ERROR =
	"Something went wrong on our side and this wasn't saved. Try again in a moment.";

/**
 * The submit function of a record form page. In the list's sheet a save closes it, refreshes the list and toasts
 * message; a refusal stays in the sheet; a failure keeps the sheet and every value, with the sheet's alert
 * (failedSave). As a page, SvelteKit applies the answer, and message is
 * toasted after a redirect. A second tap sends nothing (once).
 */
export function savedInSheet(message: string): SubmitFunction {
	return once(() => async ({ result, update }) => {
		if (result.type === 'error') {
			failedSave(SERVER_ERROR);
			return;
		}
		if (!openRecord() || result.type === 'failure') {
			await update({ reset: false, navigate: !openRecord() });
			if (result.type === 'redirect') toast(message);
			return;
		}
		history.back();
		for (let i = 0; i < 100 && openRecord(); i++) await new Promise((r) => setTimeout(r, 20));
		await invalidateAll();
		toast.dismiss();
		toast(message);
	});
}
