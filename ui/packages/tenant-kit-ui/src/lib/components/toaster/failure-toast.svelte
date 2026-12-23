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

	// A leaving toast still takes a tap.
	let pressed = false;
	function tryAgain() {
		if (pressed) return;
		pressed = true;
		closeToast?.();
		retry?.();
	}
</script>

<div role="alert" class="flex w-full items-center gap-3">
	<span class="flex-1">{message}</span>
	{#if signIn}
		<Button variant="toast" href="/login" target="_blank">Sign in</Button>
	{:else if retry}
		<Button variant="toast" onclick={tryAgain}>Try again</Button>
	{/if}
</div>
