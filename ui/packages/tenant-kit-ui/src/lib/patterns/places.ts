import type { SaveFailure } from './save-failure.js';

/** What an alert or a toast says of a save that failed, and the step it offers, if there is one. */
export type Told = Pick<SaveFailure, 'title' | 'sentence' | 'offer'>;

/**
 * Where a failed save is told: an open FormSheet, or a FormFrame that is a page. `unanswered` is set once a save made
 * there got no answer, so that the page under a sheet shows what is stored when the sheet closes.
 */
export type FormPlace = { sheet: boolean; unanswered?: boolean; fail(told: Told): void };

// The last one is the one in front: a sheet lies over the page that opened it.
const places: FormPlace[] = [];
let opened = 0;
let whenClosed: (() => void)[] = [];

/** Called by an open FormSheet and by FormFrame as a page, so a failure reaches them; the returned function lets go. */
export function registerForm(place: FormPlace): () => void {
	places.push(place);
	if (place.sheet) opened++;
	return () => {
		places.splice(places.indexOf(place), 1);
		if (sheetOpen()) return;
		for (const go of whenClosed) go();
		whenClosed = [];
	};
}

/** The form in front, if one is open. */
export const frontForm = () => places.at(-1);
export const isOpen = (place: FormPlace) => places.includes(place);
export const sheetOpen = () => places.some((place) => place.sheet);
/** Whether the page itself is a form, under any sheet. */
export const pageIsForm = () => places.some((place) => !place.sheet);
/** How many sheets have been opened so far. */
export const sheetsOpened = () => opened;
/** Resolves once no sheet is open. */
export const sheetsClosed = () =>
	new Promise<void>((resolve) => (sheetOpen() ? whenClosed.push(resolve) : resolve()));
