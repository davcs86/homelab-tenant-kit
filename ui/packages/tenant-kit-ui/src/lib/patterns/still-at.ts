import { navigating, page } from '$app/state';
import { frontForm, isOpen } from './places.js';

/** Ends once no navigation is under way, or only the one that was `before`. */
export async function arrived(before?: Promise<void> | null): Promise<void> {
	while (navigating.complete && navigating.complete !== before) {
		await navigating.complete.catch(() => {});
		// SvelteKit clears `navigating` a moment after it is complete.
		await new Promise((resolve) => setTimeout(resolve));
	}
}

/**
 * Called as a form is sent, for the question its answer asks: is the person still there? They are not once the form's
 * sheet or page has gone, or the page shows another address; without `form`, only the address counts. A navigation
 * under way ends first, since an answer applied meanwhile would call them back.
 */
export function stillAt(form?: HTMLFormElement): () => Promise<boolean> {
	const path = page.url.pathname;
	const place = form && frontForm();
	return async () => {
		await arrived();
		if (page.url.pathname !== path) return false;
		return form === undefined || (form.isConnected && (place === undefined || isOpen(place)));
	};
}
