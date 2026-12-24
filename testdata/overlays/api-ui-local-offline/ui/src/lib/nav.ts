import { navIcons, type NavEntry } from '@hom3lab/tenant-kit-ui';

// The sample's entries, then two offline screens: one for people whose role reads items only, one that no role opens.
export const nav: NavEntry[] = [
	{ href: '/', label: 'Home', icon: navIcons.home, primary: true },
	{ href: '/items', label: 'Items' },
	{ href: '/items/new', label: 'Add item' },
	{ href: '/ride', label: 'Stock', permission: 'item:read' },
	{ href: '/ride?vault', label: 'Vault', permission: 'vault:open' }
];
