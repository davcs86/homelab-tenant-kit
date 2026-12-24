import { onMount } from 'svelte';

/** The time zone of the browser; undefined on the server and until the component is mounted, so both draw the same. */
export function readerZone(): { readonly current: string | undefined } {
	let zone = $state<string>();
	onMount(() => {
		zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
	});
	return {
		get current() {
			return zone;
		}
	};
}
