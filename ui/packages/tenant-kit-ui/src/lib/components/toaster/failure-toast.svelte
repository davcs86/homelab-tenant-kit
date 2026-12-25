<script lang="ts">
	import type { Told } from '../../patterns/places.js';
	import { Button } from '../button/index.js';

	let {
		message,
		retry,
		offer,
		closeToast
	}: {
		message: string;
		retry?: () => void;
		offer?: Told['offer'];
		closeToast?: () => void;
	} = $props();

	// svelte-sonner makes the toast around it a live region too, and the words would be read twice.
	const alone = (alert: HTMLElement) =>
		alert.closest('[data-sonner-toast]')?.setAttribute('aria-live', 'off');

	// A leaving toast still takes a tap.
	let pressed = false;
	function tryAgain() {
		if (pressed) return;
		pressed = true;
		closeToast?.();
		retry?.();
	}
</script>

<div role="alert" {@attach alone} class="flex w-full flex-wrap items-center justify-end gap-x-3">
	<span class="min-w-0 grow basis-[min-content] wrap-break-word">{message}</span>
	{#if offer === 'sign-in'}
		<Button variant="toast" href="/login" target="_blank">Sign in</Button>
	{:else if offer === 'reload'}
		<Button variant="toast" onclick={() => location.reload()}>Reload</Button>
	{:else if retry}
		<Button variant="toast" onclick={tryAgain}>Try again</Button>
	{/if}
</div>
