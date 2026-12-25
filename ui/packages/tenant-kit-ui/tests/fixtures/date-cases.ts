/** Instants and what they are written as, seen on Tuesday 22 December 2026 at 09:50 in Madrid. */
export const NOW = new Date('2026-12-22T08:50:00Z');
export const MADRID = 'Europe/Madrid';

export const WHEN: [instant: string, zone: string, text: string][] = [
	['2026-12-22T08:37:59Z', MADRID, '09:37'],
	['2026-12-21T23:00:00Z', MADRID, '00:00'],
	['2026-12-22T22:59:00Z', MADRID, '23:59'],
	['2026-12-21T22:59:00Z', MADRID, 'Yesterday 23:59'],
	['2026-12-21T08:37:00Z', MADRID, 'Yesterday 09:37'],
	['2026-12-20T22:59:00Z', MADRID, '20 Dec, 23:59'],
	['2026-09-02T07:05:00Z', MADRID, '2 Sep, 09:05'],
	['2025-12-31T23:00:00Z', MADRID, '1 Jan, 00:00'],
	['2025-12-31T22:59:00Z', MADRID, '31 Dec 2025'],
	['2025-12-22T08:37:00Z', MADRID, '22 Dec 2025'],
	// To come: the day has no word, and a later year keeps the time.
	['2026-12-23T08:37:00Z', MADRID, '23 Dec, 09:37'],
	['2027-01-05T08:37:00Z', MADRID, '5 Jan 2027, 09:37'],
	// One instant is today, yesterday or a day ahead by the zone it is read in.
	['2026-12-21T23:30:00Z', 'UTC', 'Yesterday 23:30'],
	['2026-12-21T23:30:00Z', 'Asia/Tokyo', '08:30'],
	['2026-12-22T07:30:00Z', 'America/Los_Angeles', 'Yesterday 23:30'],
	// Madrid leaves summer time on 25 October 2026: that day has 25 hours.
	['2026-10-25T00:30:00Z', MADRID, '25 Oct, 02:30'],
	['2026-10-25T01:30:00Z', MADRID, '25 Oct, 02:30']
];

/** The same around New Year: a time of last year keeps its clock while its day is at most 30 days back. */
export const LAST_YEAR: [instant: string, now: string, zone: string, text: string][] = [
	['2026-12-31T08:37:00Z', '2027-01-01T08:50:00Z', MADRID, 'Yesterday 09:37'],
	['2026-12-31T08:37:00Z', '2027-01-02T08:50:00Z', MADRID, '31 Dec 2026, 09:37'],
	// 21 December is 30 days before 20 January. The days count, not the hours: these two are nearly 31 days apart.
	['2026-12-20T23:00:00Z', '2027-01-20T22:59:00Z', MADRID, '21 Dec 2026, 00:00'],
	['2026-12-20T22:59:00Z', '2027-01-19T23:00:00Z', MADRID, '20 Dec 2026'],
	// One instant is 30 or 31 days back by the zone it is read in.
	['2026-12-20T23:30:00Z', '2027-01-20T08:50:00Z', MADRID, '21 Dec 2026, 00:30'],
	['2026-12-20T23:30:00Z', '2027-01-20T08:50:00Z', 'UTC', '20 Dec 2026'],
	['2026-12-20T23:30:00Z', '2027-01-20T07:30:00Z', 'America/Los_Angeles', '20 Dec 2026, 15:30']
];

export const HEADINGS: [at: string, zone: string, text: string][] = [
	['2026-12-21T23:00:00Z', MADRID, 'Today'],
	['2026-12-21T22:59:00Z', MADRID, 'Yesterday'],
	['2026-12-22T23:00:00Z', MADRID, 'Tomorrow'],
	['2026-12-20T08:00:00Z', MADRID, '20 Dec'],
	['2025-12-22T08:00:00Z', MADRID, '22 Dec 2025'],
	// A calendar date is that day in every zone.
	['2026-12-22', MADRID, 'Today'],
	['2026-12-22', 'America/Los_Angeles', 'Today'],
	['2026-12-22', 'Pacific/Auckland', 'Today'],
	['2026-12-21', 'Asia/Tokyo', 'Yesterday'],
	['2024-02-29', MADRID, '29 Feb 2024']
];
