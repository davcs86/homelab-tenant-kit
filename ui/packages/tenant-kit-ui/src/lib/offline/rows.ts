import type { Entry } from './entries.js';

export type SyncRow = { key: string; entries: Entry[] };

/** The rows of the sync sheet: entries that share a group, a state and a refusal are one, in the order of their first. */
export function syncRows(entries: Entry[]): SyncRow[] {
	const rows = new Map<string, SyncRow>();
	for (const e of entries) {
		const key =
			e.group === undefined
				? `entry:${e.id}`
				: `group:${e.group}:${e.state}:${e.refusal?.name ?? ''}`;
		const row = rows.get(key);
		if (row) row.entries.push(e);
		else rows.set(key, { key, entries: [e] });
	}
	return [...rows.values()];
}
