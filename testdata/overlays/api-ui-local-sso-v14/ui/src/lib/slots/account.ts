import type { ServerLoadEvent } from '@sveltejs/kit';
import type { Component } from 'svelte';
import type { Clients } from '@hom3lab/tenant-kit-server';
import TenantSection from './TenantSection.svelte';

/** A section of the account page: the kit draws it after its own, in a card titled title. */
export type AccountSection = {
	id: string;
	title: string;
	component: Component<{ data: any }>;
	load?: (event: ServerLoadEvent, api: Clients) => unknown;
};

// Kit CI's overlay: one section, whose load asks the API who the session's person is.
export const sections: AccountSection[] = [
	{
		id: 'tenant',
		title: 'Tenant section',
		component: TenantSection,
		load: async (_event, api) => ({ username: (await api.session.whoAmI({})).user?.username ?? '' })
	}
];
