// The second tap of a double tap comes at the place of the first and within this time. `detail` counts the clicks of a
// mouse; phones leave it at 1. The first tap comes before the dialog, so the clicks are read from the window.
const WITHIN_MS = 500;
const WITHIN_PX = 24;

let last: MouseEvent | undefined;
let second: MouseEvent | undefined;

if (typeof window !== 'undefined')
	window.addEventListener(
		'click',
		(event) => {
			// A key or a script clicks without a tap.
			if (event.detail === 0) return;
			const near =
				last !== undefined &&
				event.timeStamp - last.timeStamp < WITHIN_MS &&
				Math.hypot(event.clientX - last.clientX, event.clientY - last.clientY) < WITHIN_PX;
			second = near || event.detail > 1 ? event : undefined;
			last = event;
		},
		{ capture: true, passive: true }
	);

/** Drops the second tap of a double tap, so it does not answer what the first one opened. */
export function dropSecondTap(event: MouseEvent) {
	if (event !== second) return;
	event.preventDefault();
	event.stopPropagation();
}
