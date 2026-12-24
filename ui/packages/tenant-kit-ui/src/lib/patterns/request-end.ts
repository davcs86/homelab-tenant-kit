/** How long an answer that has come may wait for the function that takes it. */
const TAKEN_MS = 1000;
/** WebKit does not report a request that failed. No answer comes this late: the kit's server waits 5 s for the API. */
const LOST_MS = 30_000;

export type SentRequest = {
	/** Whether the request has ended, and its answer is not taken yet. */
	over: () => boolean;
	/** For the callback, as it starts. */
	taken: () => void;
	/** Whether the answer was taken: false a second after the end of the request, when nobody has. */
	settled: Promise<boolean>;
};

/**
 * Watches the request that `enhance` sends to `action` next, by the browser's resource timing: nothing else tells a
 * submit function whose callback is never called. `lost` is called when nobody takes the answer.
 */
export function watchRequest(action: URL, lost: () => void): SentRequest {
	const since = performance.now();
	// The address may change after the request has gone out, for the submit function that waits meanwhile.
	const { href } = action;
	let settle!: (taken: boolean) => void;
	const settled = new Promise<boolean>((resolve) => (settle = resolve));
	const nobody = () => {
		settle(false);
		lost();
	};
	let ended = false;
	let timer = setTimeout(nobody, LOST_MS);
	const look = (entries: PerformanceEntryList) => {
		const sent = ({ name, startTime }: PerformanceEntry) =>
			(name === href || name === action.href) && startTime >= since;
		if (ended || !entries.some(sent)) return;
		ended = true;
		clearTimeout(timer);
		timer = setTimeout(nobody, TAKEN_MS);
	};
	const observer = new PerformanceObserver((list) => look(list.getEntries()));
	observer.observe({ type: 'resource' });
	return {
		over() {
			look(observer.takeRecords());
			return ended;
		},
		taken() {
			settle(true);
			ended = false;
			clearTimeout(timer);
			observer.disconnect();
		},
		settled
	};
}
