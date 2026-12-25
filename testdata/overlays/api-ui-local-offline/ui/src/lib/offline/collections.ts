import type { Collections, Outbox, Store, Unsent } from '@hom3lab/tenant-kit-ui/offline';

// The sample's, and drafts: rows that no entry of the outbox stands for, which unsent tells the kit of.
export const collections: Collections = { items: { keyPath: 'id' }, drafts: { keyPath: 'id' } };
export const version = 1;
export function migrate(db: IDBDatabase, from: number): void {
	void db;
	void from;
}

export const names: Record<string, string> = {
	'/reports.v1.ReportsService/CreateItem': 'Add item'
};

export const refusals: Record<string, string> = {
	item_exists: 'This item is already in your list'
};

export const applied: Record<string, Parameters<Outbox['onApplied']>[1]> = {
	'/reports.v1.ReportsService/CreateItem': (tx, entry) => {
		if (entry.group !== undefined) tx.delete('items', entry.group);
	}
};

export async function unsent(store: Store): Promise<Unsent | undefined> {
	const count = (await store.list('drafts')).length;
	const sentence =
		count === 1 ? '1 draft is on this device only.' : `${count} drafts are on this device only.`;
	return { count, sentence, href: '/drafts', link: 'Your drafts' };
}
