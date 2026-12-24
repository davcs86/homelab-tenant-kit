// trackstand's own class, unchanged but for its imports: a submit function that calls `savedAs` inside, as v1.6.0 let it.
// A settings card (Settings, Sharing privacy) sent in place: the page stays, and so does a ride recorded on it. Each
// card keeps its own answer; without JavaScript the answer comes with the page.
import { savedAs, toast } from '../../../src/lib/index.js';
import { tick } from 'svelte';
import type { SubmitFunction } from '$app/forms';
import { refreshAll } from '$app/navigation';
import { tellLate } from './late-answer.js';

type Errors = Record<string, string>;

export type CardAnswer = {
	saved?: boolean;
	/** The fields to show, not saved ("Set from maximum heart rate"). */
	filled?: boolean;
	refused?: string;
	stale?: string;
	errors?: Errors;
	values?: Record<string, string | string[]>;
};

/** Shows value in a field as if it was typed. */
export function put(field: HTMLInputElement, value: string): void {
	field.value = value;
	field.dispatchEvent(new Event('input', { bubbles: true }));
}

/** Notes what is changed in form from now on; `putBack` sets it again over the values that came with an answer. */
function changesIn(form: HTMLFormElement) {
	// eslint-disable-next-line svelte/prefer-svelte-reactivity -- the notes are read once, and nothing draws them
	const changes = new Map<HTMLInputElement, { value: string; checked: boolean }>();
	const note = ({ target }: Event) => {
		if (!(target instanceof HTMLInputElement)) return;
		// Moved to the end: of a group's radios the last one chosen is set last.
		changes.delete(target);
		changes.set(target, { value: target.value, checked: target.checked });
	};
	form.addEventListener('input', note);
	return {
		stop: () => form.removeEventListener('input', note),
		putBack() {
			for (const [field, { value, checked }] of changes) {
				if (field.type !== 'checkbox' && field.type !== 'radio') {
					if (field.value !== value) put(field, value);
				} else if (field.checked !== checked) field.click();
			}
		}
	};
}

export class CardForm {
	/** The last answer; a save made in place is told in a toast instead. */
	answer = $state.raw<CardAnswer>();
	busy = $state(false);
	/** What was posted without JavaScript and refused. In place the fields still hold it. */
	typed = $state.raw<CardAnswer['values']>();

	/** `around` runs before a saved card's data is loaded again; what it returns runs after. */
	constructor(
		readonly title: string,
		first: CardAnswer | null | undefined,
		private readonly around?: () => (() => Promise<void> | void) | void
	) {
		this.answer = first ?? undefined;
		this.typed = first?.values;
	}

	value(field: string, stored: number): string {
		const typed = this.typed?.[field];
		return typeof typed === 'string' ? typed : String(stored);
	}

	checked(field: string, stored: boolean): boolean {
		return this.typed ? this.typed[field] !== undefined : stored;
	}

	submit: SubmitFunction<CardAnswer, CardAnswer> = (input) => {
		if (this.busy) return input.cancel();
		this.busy = true;
		const form = input.formElement;
		const changes = changesIn(form);
		const failed = savedAs('')(input);
		return async (done) => {
			const { result } = done;
			try {
				if (!form.isConnected) {
					if (result.type === 'success' && result.data?.filled) return;
					await tellLate(result, {
						saved: `${this.title} saved`,
						notSaved: `${this.title} not saved.`
					});
				} else if (result.type === 'error') await (await failed)?.({ ...done, result });
				else if (result.type === 'redirect') await done.update();
				else await this.show(form, changes, result.data);
			} finally {
				changes.stop();
				this.busy = false;
			}
		};
	};

	/** The card keeps its own answer, so SvelteKit's `form` is left alone: only what is stored is loaded again. */
	private async show(
		form: HTMLFormElement,
		changes: ReturnType<typeof changesIn>,
		answer: CardAnswer | undefined
	): Promise<void> {
		// A stale card needs the version that is stored now, or every further save is refused too.
		if (answer?.saved || answer?.stale) {
			const after = answer.saved ? this.around?.() : undefined;
			await refreshAll();
			this.typed = undefined;
			await tick();
			await after?.();
		}
		changes.stop();
		if (answer?.filled) {
			for (const [name, value] of Object.entries(answer.values ?? {})) {
				const field = form.elements.namedItem(name);
				if (field instanceof HTMLInputElement) put(field, String(value));
			}
		}
		changes.putBack();
		if (answer?.saved) {
			this.answer = undefined;
			toast.dismiss();
			toast(`${this.title} saved`);
		} else this.answer = answer;
	}
}
