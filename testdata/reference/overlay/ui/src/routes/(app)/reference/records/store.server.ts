// The record list's items, in this server's memory only: the reference tenant demonstrates a list whose Add and
// Edit open FormSheets over their own pages, with nothing of its own in the API. control/+server.ts resets it.

export type Item = { id: string; name: string; kind: string; due: string; note: string };

/** What the reference specs seed: fixed values, so the list renders the same on every run. */
const SEED: Item[] = [
	{ id: 'item-1', name: 'Quarterly report', kind: 'Document', due: '2026-12-04', note: '' },
	{ id: 'item-2', name: 'Stock count', kind: 'Task', due: '2026-12-09', note: 'Both stores.' },
	{
		id: 'item-3',
		name: 'Supplier review with a name long enough to wrap on a phone',
		kind: 'Meeting',
		due: '2026-12-15',
		note: ''
	}
];

export const KINDS = ['Document', 'Task', 'Meeting'] as const;

let items: Item[] = [];
let next = 1;
let failNext = false;

export const list = (): Item[] => items;
export const find = (id: string): Item | undefined => items.find((i) => i.id === id);

export function add(item: Omit<Item, 'id'>): Item {
	const made = { ...item, id: `new-${next++}` };
	items = [...items, made];
	return made;
}

export function update(item: Item): boolean {
	if (!find(item.id)) return false;
	items = items.map((i) => (i.id === item.id ? item : i));
	return true;
}

/** empty: no items; seeded: the fixed three; and the next save fails as a server error would. */
export function control(action: string): boolean {
	switch (action) {
		case 'empty':
			items = [];
			failNext = false;
			return true;
		case 'seeded':
			items = SEED.map((i) => ({ ...i }));
			failNext = false;
			return true;
		case 'fail-next':
			failNext = true;
			return true;
		default:
			return false;
	}
}

/** True once after control('fail-next'): the save that reads it fails. */
export function failing(): boolean {
	const fail = failNext;
	failNext = false;
	return fail;
}

/** The fields a form posts, and the refusal of each that is wrong. */
export function read(form: FormData): { item: Omit<Item, 'id'>; errors: Record<string, string> } {
	const text = (name: string) => {
		const v = form.get(name);
		return typeof v === 'string' ? v.trim() : '';
	};
	const item = { name: text('name'), kind: text('kind'), due: text('due'), note: text('note') };
	const errors: Record<string, string> = {};
	if (!item.name) errors.name = 'Enter a name';
	if (!KINDS.includes(item.kind as (typeof KINDS)[number])) errors.kind = 'Choose a kind';
	if (!/^\d{4}-\d{2}-\d{2}$/.test(item.due)) errors.due = 'Enter a date as YYYY-MM-DD';
	return { item, errors };
}
