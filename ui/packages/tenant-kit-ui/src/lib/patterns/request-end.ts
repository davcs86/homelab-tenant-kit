/** How long an answer that has come may wait for the function that takes it. */
const TAKEN_MS = 1000;
/** WebKit does not report a request that failed. No answer comes this late: the kit's server waits 5 s for the API. */
const LOST_MS = 30_000;

/**
 * Watches the request that `enhance` sends to `action` next, by the browser's resource timing: nothing else tells a
 * submit function whose callback is never called. `over` says whether that request has ended; `lost` is called a second
 * after its end, unless `taken`, which the callback calls as it starts, came first.
 */
export function watchRequest(
	action: URL,
	lost: () => void
): { over: () => boolean; taken: () => void } {
	const since = performance.now();
	let ended = false;
	let timer = setTimeout(lost, LOST_MS);
	const look = (entries: PerformanceEntryList) => {
		if (ended || !entries.some((e) => e.name === action.href && e.startTime >= since)) return;
		ended = true;
		clearTimeout(timer);
		timer = setTimeout(lost, TAKEN_MS);
	};
	const observer = new PerformanceObserver((list) => look(list.getEntries()));
	observer.observe({ type: 'resource' });
	return {
		over() {
			look(observer.takeRecords());
			return ended;
		},
		taken() {
			ended = false;
			clearTimeout(timer);
			observer.disconnect();
		}
	};
}
