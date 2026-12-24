import { navIcons, type NavEntry } from '@hom3lab/tenant-kit-ui';

// Kit CI's overlay (testdata/overlays/README.md): three primary entries, the widest names a tenant has, so that the
// kit's targets.spec.ts measures a full tab bar.
export const nav: NavEntry[] = [
	{ href: '/', label: 'Home', icon: navIcons.home, primary: true },
	{ href: '/?timeline', label: 'Timeline', primary: true },
	{ href: '/?insights', label: 'Insights', primary: true }
];
