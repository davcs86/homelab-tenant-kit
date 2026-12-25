/** An instant (a Date, its milliseconds, or ISO 8601), or a calendar date ("2026-12-22"), that day in every zone. */
export type DateLike = Date | number | string;

type Wall = { year: number; month: number; day: number; time: string; seconds: string };

const CALENDAR_DATE = /^\d{4}-\d{2}-\d{2}$/;
// Our own names, so that a server and a browser with other language data write the same.
const MONTHS = 'Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec'.split(' ');
const DAY = 24 * 60 * 60 * 1000;
/** How many days back a time of an earlier year still has its clock. */
const CLOCK_DAYS = 30;

// Slow to make, and a list asks for many times of one zone.
const formats = new Map<string, Intl.DateTimeFormat>();

function wall(at: DateLike, zone: string): Wall {
	if (typeof at === 'string' && CALENDAR_DATE.test(at)) zone = 'UTC';
	let format = formats.get(zone);
	if (!format) {
		format = new Intl.DateTimeFormat('en-US', {
			timeZone: zone,
			year: 'numeric',
			month: 'numeric',
			day: 'numeric',
			hour: '2-digit',
			minute: '2-digit',
			second: '2-digit',
			hourCycle: 'h23'
		});
		formats.set(zone, format);
	}
	const parts = format.formatToParts(new Date(at));
	const part = (type: string) => parts.find((p) => p.type === type)?.value ?? '';
	return {
		year: Number(part('year')),
		month: Number(part('month')),
		day: Number(part('day')),
		time: `${part('hour')}:${part('minute')}`,
		seconds: part('second')
	};
}

/** Whole days from `now`'s day to `at`'s: 0 today, -1 yesterday. */
const daysFrom = (at: Wall, now: Wall) =>
	(Date.UTC(at.year, at.month - 1, at.day) - Date.UTC(now.year, now.month - 1, now.day)) / DAY;

const label = (at: Wall, now: Wall) =>
	`${at.day} ${MONTHS[at.month - 1]}${at.year === now.year ? '' : ` ${at.year}`}`;

/** The clock time in `zone`: "09:37", or with `seconds` "09:37:05". */
export function clock(instant: DateLike, zone: string, seconds = false): string {
	const at = wall(instant, zone);
	return seconds ? `${at.time}:${at.seconds}` : at.time;
}

/** The day in `zone`: "22 Dec", with its year where that is not the year of `now`. */
export const dayLabel = (at: DateLike, now: Date | number, zone: string): string =>
	label(wall(at, zone), wall(now, zone));

/** The heading of a day in a list: "Today", "Yesterday", "Tomorrow", else its `dayLabel`. */
export function dayHeading(at: DateLike, now: Date | number, zone: string): string {
	const [day, today] = [wall(at, zone), wall(now, zone)];
	const words = new Map([
		[-1, 'Yesterday'],
		[0, 'Today'],
		[1, 'Tomorrow']
	]);
	return words.get(daysFrom(day, today)) ?? label(day, today);
}

/**
 * An instant as every screen writes it (DESIGN 9): "09:37" today, "Yesterday 09:37", "22 Dec, 09:37" this year. One of
 * an earlier year is "31 Dec 2026, 09:37" up to 30 days back and "22 Nov 2026" before that; one of a later year is still
 * to come, and keeps its time.
 */
export function when(instant: DateLike, now: Date | number, zone: string): string {
	const [at, today] = [wall(instant, zone), wall(now, zone)];
	const days = daysFrom(at, today);
	if (days === 0) return at.time;
	if (days === -1) return `Yesterday ${at.time}`;
	return at.year < today.year && days < -CLOCK_DAYS
		? label(at, today)
		: `${label(at, today)}, ${at.time}`;
}

// Two clocks that agree are read on some 700 days, and a chart asks each time it is drawn.
const agreed = new Map<string, boolean>();

/** Whether two clocks agree on every day from a year back to a year ahead. Engines give one zone different names. */
function agree(zone: string, other: string): boolean {
	const pair = `${zone} ${other}`;
	let same = agreed.get(pair);
	if (same === undefined) {
		const now = Date.now();
		same = true;
		try {
			for (let at = now - 366 * DAY; same && at <= now + 366 * DAY; at += DAY) {
				const [a, b] = [wall(at, zone), wall(at, other)];
				same = a.time === b.time && a.day === b.day;
			}
		} catch {
			same = false; // A name this engine does not know.
		}
		agreed.set(pair, same);
	}
	return same;
}

/** The one line of a page whose times are not in the zone of its reader; '' where they are. */
export const zoneLine = (zone: string, reader: string | undefined): string =>
	zone === reader || (reader && agree(zone, reader)) ? '' : `Times are in ${zone}`;
