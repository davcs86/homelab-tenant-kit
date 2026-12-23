import { expect, onTestFinished, vi } from 'vitest';
import {
	render,
	type Component,
	type ComponentImport,
	type ComponentOptions
} from 'vitest-browser-svelte';
import { page } from './app/kit.svelte.js';

/**
 * Waits for every animation on the element and inside it to finish. A sheet slides in for 200 ms, and the box
 * `getBoundingClientRect()` gives for a translated element carries float rounding (43.99994 px for a 44 px row), so a
 * test measures a sheet once it has settled where the user sees it.
 */
export async function settled(element: Element) {
	await Promise.all(
		element.getAnimations({ subtree: true }).map((animation) => animation.finished)
	);
}

/** Leaves no sheet's history entry behind: Back closes an open sheet, as it does in the browser. */
export async function closeAnyDrawer(): Promise<void> {
	while (Object.keys(page.state).length > 0) {
		const { state } = page;
		history.back();
		await vi.waitFor(() => expect(page.state).not.toBe(state));
	}
}

/** Renders a screen inside a `<main>`, where an app shell puts it. */
export async function renderInMain<C extends Component>(
	component: ComponentImport<C>,
	props: NonNullable<ComponentOptions<C>['props']>
) {
	const main = document.body.appendChild(document.createElement('main'));
	onTestFinished(() => main.remove());
	const options = { props, target: main } as ComponentOptions<C>;
	return render(component, options, { baseElement: document.body });
}
