import type { Component } from 'svelte';

/**
 * An entry of the app's navigation. Up to three `primary` entries are the phone's tabs, and without one Users is, or
 * else the first entry; `note` shows in More.
 */
export type NavEntry = {
	href: string;
	label: string;
	/** A Lucide icon, or one of `navIcons`; without it the entry shows a dot. */
	icon?: Component;
	primary?: boolean;
	note?: string;
	/** The generated layouts leave the entry out for a person who does not hold it: presentation, the API still decides. */
	permission?: string;
	/**
	 * More sections the entry is current in (kit v1.4.2): path patterns, each `/`-separated, where a segment `*` is
	 * exactly one path segment and every other segment is literal: `['/kids/' + '*' + '/growth']` reads as /kids, any one
	 * segment, then /growth, for an entry whose href redirects there. The entry is current at or under its href, or at
	 * or under any of them.
	 */
	match?: string[];
	/**
	 * The group the entry stands under in the side nav and in More (kit v1.8): entries that follow one another with the
	 * same group share one heading. With a group on any entry the side nav keeps the entries' own order.
	 */
	group?: string;
};

export type NavLink = NavEntry & { kind: 'link'; current: boolean };
/** An entry as the shell draws it: a link, or one of the shell's own two actions, which come last. */
export type NavItem =
	NavLink | { kind: 'theme' | 'signout'; label: string; note?: string; current: false };

/** A run of items under one heading: a group's entries, entries with no group, or the shell's two actions. */
export type NavGroup = { label?: string; actions: boolean; items: NavItem[] };

/** A key for `{#each}`: an entry's href, or the action's kind. */
export const navKey = (item: NavItem): string => (item.kind === 'link' ? item.href : item.kind);

const MAX_TABS = 3;
/** The kit's own entry that is the tab of a person none of whose entries is `primary`: an administrator's work. */
const KIT_TAB = '/admin/users';

function pathOf(href: string): string {
	return new URL(href, 'http://x').pathname;
}

/** How much of pathname href's section covers (the length of its path), or -1 when pathname is outside it. */
function hrefMatch(href: string, pathname: string): number {
	const path = pathOf(href);
	if (path === '/') return pathname === '/' ? 1 : -1;
	const at = pathname === path || pathname.startsWith(path.endsWith('/') ? path : `${path}/`);
	return at ? path.length : -1;
}

/** Refuses a match pattern that is not a path of whole, non-empty segments, `*` standing alone for one. */
function checkPattern(entry: NavEntry, pattern: string): void {
	const segments = pattern.split('/').slice(1);
	if (
		!pattern.startsWith('/') ||
		segments.some((s) => s === '' || (s.includes('*') && s !== '*'))
	) {
		throw new Error(
			`navModel: ${entry.label}: match ${pattern} must be a path that starts with /, has no empty segment, and uses * only alone, for one segment (no **)`
		);
	}
}

/** How much of pathname pattern covers (the length of the path prefix it matched), or -1. */
function patternMatch(pattern: string, pathname: string): number {
	const want = pattern.split('/').slice(1);
	const have = pathname.split('/').slice(1);
	if (have.length < want.length) return -1;
	for (let i = 0; i < want.length; i++) {
		if (want[i] === '*' ? have[i] === '' : want[i] !== have[i]) return -1;
	}
	return `/${have.slice(0, want.length).join('/')}`.length;
}

/** How much of pathname the entry covers, by its href or its closest pattern; -1 when it does not. */
function entryMatch(entry: NavEntry, pathname: string): number {
	return Math.max(
		hrefMatch(entry.href, pathname),
		...(entry.match ?? []).map((p) => patternMatch(p, pathname))
	);
}

/**
 * One list, three views (DESIGN principle 5): the phone's tabs, its More sheet and the side nav. A child route counts
 * as its section, by an entry's href or its match patterns; where sections nest (/account and /account/tokens), the
 * closest one is current: the entry that covers the longest part of the path, the earlier one on a tie.
 */
export function navModel(
	entries: NavEntry[],
	pathname: string
): { tabs: NavLink[]; more: NavItem[]; side: NavItem[] } {
	for (const e of entries) for (const p of e.match ?? []) checkPattern(e, p);
	let closest: NavEntry | undefined;
	let best = -1;
	for (const e of entries) {
		const covered = entryMatch(e, pathname);
		if (covered > best) [closest, best] = [e, covered];
	}
	const links: NavLink[] = entries.map((e) => ({ ...e, kind: 'link', current: e === closest }));
	const primary = links.filter((e) => e.primary).slice(0, MAX_TABS);
	// More is never the only tab.
	const alone = links.find((e) => e.href === KIT_TAB) ?? links[0];
	const tabs = primary.length > 0 || !alone ? primary : [alone];
	const actions: NavItem[] = [
		{ kind: 'theme', label: 'Change theme', current: false },
		{ kind: 'signout', label: 'Sign out', note: 'This device', current: false }
	];
	const more = [...links.filter((e) => !tabs.includes(e)), ...actions];
	const grouped = entries.some((e) => e.group);
	return { tabs, more, side: grouped ? [...links, ...actions] : [...tabs, ...more] };
}

/** Whether any item names a group: the shell then draws headings and keeps the entries' own order. */
export const hasNavGroups = (items: NavItem[]): boolean =>
	items.some((item) => item.kind === 'link' && !!item.group);

/**
 * The items as the runs the shell draws (DESIGN §3.1): neighbours of one group together under its name, entries with
 * no group between them as a run without one, and the shell's own two actions as the last run.
 */
export function navGroups(items: NavItem[]): NavGroup[] {
	const runs: NavGroup[] = [];
	for (const item of items) {
		const actions = item.kind !== 'link';
		const label = item.kind === 'link' ? item.group || undefined : undefined;
		const last = runs.at(-1);
		if (last && last.actions === actions && last.label === label) last.items.push(item);
		else runs.push({ label, actions, items: [item] });
	}
	return runs;
}
