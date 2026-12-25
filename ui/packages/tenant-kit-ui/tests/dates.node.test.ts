import { render } from 'svelte/server';
import { describe, expect, it } from 'vitest';
import { clock, dayHeading, dayLabel, when, zoneLine } from '../src/lib/dates.js';
import AccessTokensScreen from '../src/lib/screens/AccessTokensScreen.svelte';
import { HEADINGS, LAST_YEAR, MADRID, NOW, WHEN } from './fixtures/date-cases.js';

describe('dates, on the server', () => {
	it.each(WHEN)('%s in %s is "%s"', (instant, zone, text) =>
		expect(when(instant, NOW, zone)).toBe(text)
	);
	it.each(LAST_YEAR)('%s, seen at %s in %s, is "%s"', (instant, now, zone, text) =>
		expect(when(instant, new Date(now), zone)).toBe(text)
	);
	it.each(HEADINGS)('the heading of %s in %s is "%s"', (at, zone, text) =>
		expect(dayHeading(at, NOW, zone)).toBe(text)
	);

	it('take a Date and its milliseconds as well', () => {
		const at = new Date('2026-12-21T08:37:00Z');
		expect(when(at, NOW, MADRID)).toBe('Yesterday 09:37');
		expect(when(at.getTime(), NOW.getTime(), MADRID)).toBe('Yesterday 09:37');
	});

	it('name a day without a word where the date itself is meant', () => {
		expect(dayLabel(NOW, NOW, MADRID)).toBe('22 Dec');
		expect(dayLabel('2025-12-22', NOW, MADRID)).toBe('22 Dec 2025');
		// Neither a label nor a heading has a clock, however near the day is.
		const newYear = new Date('2027-01-02T08:50:00Z');
		expect(dayLabel('2026-12-31T08:37:00Z', newYear, MADRID)).toBe('31 Dec 2026');
		expect(dayHeading('2026-12-31T08:37:00Z', newYear, MADRID)).toBe('31 Dec 2026');
	});

	it('have the clock time alone, with seconds only where asked', () => {
		expect(clock('2026-12-22T08:37:05Z', MADRID)).toBe('09:37');
		expect(clock('2026-12-22T08:37:05Z', MADRID, true)).toBe('09:37:05');
		expect(clock('2026-12-21T23:05:00Z', MADRID)).toBe('00:05');
	});

	it('name the zone only where it is not the reader’s, or the reader’s is not known', () => {
		expect(zoneLine('America/Los_Angeles', MADRID)).toBe('Times are in America/Los_Angeles');
		expect(zoneLine(MADRID, MADRID)).toBe('');
		expect(zoneLine('UTC', undefined)).toBe('Times are in UTC');
	});

	it('two names whose clocks agree are one zone; clocks a season, an hour or a whole day apart are not', () => {
		for (const [zone, reader] of [
			['Asia/Calcutta', 'Asia/Kolkata'],
			['Europe/Kyiv', 'Europe/Kiev'],
			['UTC', 'Etc/UTC']
		] as const) {
			expect(zoneLine(zone, reader)).toBe('');
			expect(zoneLine(reader, zone)).toBe('');
		}
		for (const reader of ['UTC', 'Europe/Lisbon', 'Africa/Lagos', 'Not/AZone'])
			expect(zoneLine(MADRID, reader), reader).toBe('Times are in Europe/Madrid');
		// The same time of day, a day apart.
		expect(zoneLine('Pacific/Pago_Pago', 'Pacific/Tongatapu')).not.toBe('');
	});

	it('are in UTC on the kit’s own page, which says so to a person without JavaScript', () => {
		const year = new Date().getUTCFullYear();
		const { body } = render(AccessTokensScreen, {
			props: {
				tokens: [
					{ id: '1', name: 'ci', scopes: ['read'], expiresAt: `${year + 1}-01-31T21:05:00Z` }
				],
				scopes: [],
				onCreate: () => {},
				onRevoke: () => {},
				onDismissCreated: () => {}
			}
		});
		expect(body).toContain(`31 Jan ${year + 1}, 21:05`);
		expect(body).toMatch(/<noscript>.*Times are in UTC.*<\/noscript>/s);
	});
});
