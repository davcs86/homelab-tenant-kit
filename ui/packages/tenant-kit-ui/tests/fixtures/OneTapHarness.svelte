<script lang="ts">
	import { enhance } from '$app/forms';
	import { once } from '../../src/lib/index.js';

	// A button that adds something at once; the page's key is a new one each time the page loads.
	let { given }: { given: string } = $props();
</script>

<form method="POST" use:enhance={once(() => async () => {})}>
	<input type="hidden" name="idempotency-key" value={given} />
	<button>Add a glass</button>
</form>
