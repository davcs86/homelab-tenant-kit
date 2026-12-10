import type { Component } from 'svelte';

/** An entry of the app's navigation. Up to three `primary` entries are the phone's tabs; `note` shows in More. */
export type NavEntry = {
	href: string;
	label: string;
	icon?: Component;
	primary?: boolean;
	note?: string;
};

export type NavLink = NavEntry & { kind: 'link'; current: boolean };
/** An entry as the shell draws it: a link, or one of the shell's own two actions, which come last. */
export type NavItem =
	NavLink | { kind: 'theme' | 'signout'; label: string; note?: string; current: false };

/** A key for `{#each}`: an entry's href, or the action's kind. */
export const navKey = (item: NavItem): string => (item.kind === 'link' ? item.href : item.kind);

const MAX_TABS = 3;

function pathOf(href: string): string {
	return new URL(href, 'http://x').pathname;
}

function matches(href: string, pathname: string): boolean {
	const path = pathOf(href);
	if (path === '/') return pathname === '/';
	return pathname === path || pathname.startsWith(path.endsWith('/') ? path : `${path}/`);
}

/**
 * One list, three views (DESIGN principle 5): the phone's tabs, its More sheet and the side nav. A child route counts
 * as its section; where sections nest (/account and /account/tokens), the closest one is current.
 */
export function navModel(
	entries: NavEntry[],
	pathname: string
): { tabs: NavLink[]; more: NavItem[]; side: NavItem[] } {
	const closest = entries
		.filter((e) => matches(e.href, pathname))
		.reduce<NavEntry | undefined>(
			(best, e) => (best && pathOf(best.href).length >= pathOf(e.href).length ? best : e),
			undefined
		);
	const links: NavLink[] = entries.map((e) => ({ ...e, kind: 'link', current: e === closest }));
	const tabs = links.filter((e) => e.primary).slice(0, MAX_TABS);
	const actions: NavItem[] = [
		{ kind: 'theme', label: 'Change theme', current: false },
		{ kind: 'signout', label: 'Sign out', note: 'This device', current: false }
	];
	const more = [...links.filter((e) => !tabs.includes(e)), ...actions];
	return { tabs, more, side: [...tabs, ...more] };
}
