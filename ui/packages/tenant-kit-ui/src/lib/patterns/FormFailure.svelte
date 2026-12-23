<script lang="ts">
	import { flushSync } from 'svelte';
	import { cn } from '../utils.js';
	import FailureAlert from './FailureAlert.svelte';
	import type { Told } from './places.js';

	// The failed save of a form, stuck to the top of what scrolls until the next submit (DESIGN §4.3). `scroller` is
	// the sheet or the document; `class` gives the `top` at which it touches the scroller's edge.
	let { scroller, class: className }: { scroller: HTMLElement | null; class: string } = $props();

	let told = $state.raw<Told | null>(null);
	let height = $state(0);
	let pressed: HTMLElement | null = null;

	/** Shows the failure, and keeps the button that was pressed where it is: it is the retry. */
	export function show(next: Told | null) {
		if (!scroller || next === told) return;
		const before = pressed?.getBoundingClientRect().top;
		// Safari has no scroll anchoring, and one that has it could move the form a second time.
		scroller.style.overflowAnchor = 'none';
		flushSync(() => (told = next));
		if (pressed && before !== undefined)
			scroller.scrollTop += pressed.getBoundingClientRect().top - before;
		scroller.style.overflowAnchor = '';
	}

	export function submitted(event: SubmitEvent) {
		pressed = event.submitter;
		show(null);
	}

	// A focused field is never under the alert.
	$effect(() => {
		if (!told || !scroller) return;
		const { style } = scroller;
		style.scrollPaddingTop = `${height}px`;
		return () => (style.scrollPaddingTop = '');
	});
</script>

{#if told}
	<div class={cn('sticky z-10', className)} bind:offsetHeight={height}>
		<FailureAlert failure={told} />
	</div>
{/if}
