import { describe, expect, it } from 'vitest';
import { deviceLabel } from '../src/device-label.js';

// The API refuses any label outside ^[A-Za-z0-9 ]{1,48}$ (happybabytracker constants.go:38).
const LABEL = /^[A-Za-z0-9 ]{1,48}$/;

describe('deviceLabel', () => {
	it('names the browser and the system from a closed set of words', () => {
		for (const [ua, want] of [
			[
				'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36 Edg/120.0',
				'Edge on Windows'
			],
			[
				'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1',
				'Safari on iPhone'
			],
			[
				'Mozilla/5.0 (X11; Linux x86_64; rv:121.0) Gecko/20100101 Firefox/121.0',
				'Firefox on Linux'
			],
			[
				'Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Mobile Safari/537.36',
				'Chrome on Android'
			],
			['curl/8.5.0', 'Browser'],
			['', 'Browser']
		] as const) {
			expect(deviceLabel(ua)).toBe(want);
			expect(deviceLabel(ua)).toMatch(LABEL);
		}
	});

	it("never carries the user agent's own text", () => {
		const ua = 'Firefox/1 <script>Windows</script> ' + 'x'.repeat(10_000);
		expect(deviceLabel(ua)).toBe('Firefox on Windows');
		expect(deviceLabel(ua)).toMatch(LABEL);
	});
});
