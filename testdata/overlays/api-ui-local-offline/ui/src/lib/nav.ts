import { navIcons, type NavEntry } from '@hom3lab/tenant-kit-ui';

// The sample's entries, then two offline screens: one for people whose role reads items only, one that no role opens.
// Items and Add item stand in a group, and so does the entry nobody sees: that group's name is not drawn.
export const nav: NavEntry[] = [
	{ href: '/', label: 'Home', icon: navIcons.home, primary: true },
	{ href: '/items', label: 'Items', group: 'Stores' },
	{ href: '/items/new', label: 'Add item', group: 'Stores' },
	{ href: '/ride', label: 'Stock', permission: 'item:read' },
	{ href: '/ride?vault', label: 'Vault', permission: 'vault:open', group: 'Safe' }
];
