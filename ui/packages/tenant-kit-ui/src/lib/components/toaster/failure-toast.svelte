<script lang="ts">
	import { Button } from '../button/index.js';

	let {
		message,
		retry,
		signIn = false,
		closeToast
	}: {
		message: string;
		retry?: () => void;
		signIn?: boolean;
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

<div role="alert" {@attach alone} class="flex w-full items-center gap-3">
	<span class="flex-1">{message}</span>
	{#if signIn}
		<Button variant="toast" href="/login" target="_blank">Sign in</Button>
	{:else if retry}
		<Button variant="toast" onclick={tryAgain}>Try again</Button>
	{/if}
</div>
