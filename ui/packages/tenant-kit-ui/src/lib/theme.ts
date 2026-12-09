export const THEMES = ['light', 'dark', 'auto'] as const;
export type Theme = (typeof THEMES)[number];

export const THEME_COOKIE = 'tenantkit_theme';
const ONE_YEAR = 60 * 60 * 24 * 365;

/** The theme a stored value names; anything else is `auto`. */
export function parseTheme(value: string | null | undefined): Theme {
	return THEMES.find((t) => t === value) ?? 'auto';
}

/** The theme in a `Cookie` header or `document.cookie` string. */
export function readTheme(cookies: string): Theme {
	for (const part of cookies.split(';')) {
		const [name, ...rest] = part.trim().split('=');
		if (name === THEME_COOKIE) return parseTheme(rest.join('='));
	}
	return 'auto';
}

/** A cookie string for `document.cookie`; readable by scripts so the client can switch. */
export function themeCookie(theme: Theme, secure: boolean): string {
	return `${THEME_COOKIE}=${theme}; Path=/; Max-Age=${ONE_YEAR}; SameSite=Lax${secure ? '; Secure' : ''}`;
}

/** The theme a document shows: its choice, or for `auto` the device's colour scheme. */
export function resolvedTheme(doc: Document = document): 'light' | 'dark' {
	const theme = parseTheme(doc.documentElement.getAttribute('data-theme'));
	if (theme !== 'auto') return theme;
	return doc.defaultView?.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

/**
 * The inline script the server puts first in `<head>`: it sets `data-resolved` from `data-theme` and the device's
 * colour scheme before first paint, follows the scheme live, and follows a choice made in another tab (the
 * `storage` event `setTheme` causes). Without JavaScript the tokens' `prefers-color-scheme` block serves `auto`.
 */
export const THEME_RESOLVE_SCRIPT =
	'(function(){' +
	"var d=document.documentElement,m=matchMedia('(prefers-color-scheme: dark)');" +
	"function r(){var t=d.getAttribute('data-theme');" +
	"d.setAttribute('data-resolved',t==='light'||t==='dark'?t:m.matches?'dark':'light')}" +
	"r();m.addEventListener('change',r);" +
	"addEventListener('storage',function(e){var t=e.newValue;" +
	`if(e.key===${JSON.stringify(THEME_COOKIE)}&&(t==='light'||t==='dark'||t==='auto')){d.setAttribute('data-theme',t);r()}})` +
	'})();';

/** Stores the choice and applies it to the page at once; other open tabs follow through `localStorage`. */
export function setTheme(theme: Theme, doc: Document = document): void {
	const valid = parseTheme(theme);
	const root = doc.documentElement;
	doc.cookie = themeCookie(valid, doc.location?.protocol === 'https:');
	root.dataset.theme = valid;
	// Only where the script runs: it keeps data-resolved in step with the device afterwards.
	if (root.hasAttribute('data-resolved')) root.dataset.resolved = resolvedTheme(doc);
	try {
		doc.defaultView?.localStorage.setItem(THEME_COOKIE, valid);
	} catch {
		// Storage only lets other tabs follow; the cookie carries the choice.
	}
}

/** The stored choice. */
export function getTheme(doc: Document = document): Theme {
	return readTheme(doc.cookie);
}
