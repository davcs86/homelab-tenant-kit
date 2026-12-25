import { describe, expect, it } from 'vitest';
import { dayHeading, when } from '../src/lib/dates.js';
import AccessTokensScreen from '../src/lib/screens/AccessTokensScreen.svelte';
import { HEADINGS, LAST_YEAR, NOW, WHEN } from './fixtures/date-cases.js';
import { renderInMain } from './render.js';

describe('dates, in the browser', () => {
	it.each(WHEN)('%s in %s is "%s"', (instant, zone, text) =>
		expect(when(instant, NOW, zone)).toBe(text)
	);
	it.each(LAST_YEAR)('%s, seen at %s in %s, is "%s"', (instant, now, zone, text) =>
		expect(when(instant, new Date(now), zone)).toBe(text)
	);
	it.each(HEADINGS)('the heading of %s in %s is "%s"', (at, zone, text) =>
		expect(dayHeading(at, NOW, zone)).toBe(text)
	);

	it('are in the reader’s zone on the kit’s own page', async () => {
		const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
		const expiresAt = `${new Date().getFullYear() + 1}-01-31T21:05:00Z`;
		const screen = await renderInMain(AccessTokensScreen, {
			tokens: [{ id: 't1', name: 'ci', scopes: ['report:read'], expiresAt }],
			scopes: [],
			onCreate: () => {},
			onRevoke: () => {},
			onDismissCreated: () => {}
		});
		const time = screen.getByText(when(expiresAt, Date.now(), zone), { exact: true });
		await expect.element(time).toHaveAttribute('datetime', expiresAt);
		await expect.element(screen.getByText('Times are in UTC')).not.toBeInTheDocument();
	});
});
