/** How long ago an ISO 8601 instant was, in its largest whole unit: "3 hours ago". */
export function ago(instant: string): string {
	const minutes = Math.floor((Date.now() - Date.parse(instant)) / 60_000);
	if (!(minutes >= 1)) return 'just now';
	const [n, unit] =
		minutes < 60
			? [minutes, 'minute']
			: minutes < 1440
				? [Math.floor(minutes / 60), 'hour']
				: [Math.floor(minutes / 1440), 'day'];
	return `${n} ${unit}${n === 1 ? '' : 's'} ago`;
}
