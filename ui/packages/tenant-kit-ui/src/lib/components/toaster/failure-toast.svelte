<script lang="ts">
	import { Button } from '../button/index.js';

	let {
		message,
		retry,
		closeToast
	}: { message: string; retry: () => void; closeToast?: () => void } = $props();
</script>

<div role="alert" class="flex w-full items-center gap-3">
	<span class="flex-1">{message}</span>
	<Button
		variant="toast"
		onclick={() => {
			closeToast?.();
			retry();
		}}
	>
		Try again
	</Button>
</div>
