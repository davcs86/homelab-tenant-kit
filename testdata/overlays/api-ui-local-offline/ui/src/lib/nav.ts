import { navIcons, type NavEntry } from '@hom3lab/tenant-kit-ui';

/** The sample's entries, then one for people whose role reads items only and one that no role of this tenant opens. */
export const nav: NavEntry[] = [
	{ href: '/', label: 'Home', icon: navIcons.home, primary: true },
	{ href: '/items', label: 'Items' },
	{ href: '/items/new', label: 'Add item' },
	{ href: '/stock', label: 'Stock', permission: 'item:read' },
	{ href: '/vault', label: 'Vault', permission: 'vault:open' }
];
