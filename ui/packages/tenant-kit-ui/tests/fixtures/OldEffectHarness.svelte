<script lang="ts">
	import { invalidate } from '$app/navigation';
	import { page } from '$app/state';
	import LateAnswerHarness from './LateAnswerHarness.svelte';

	// What kit 1.9.0 asked each app to add: an app that upgrades still has it.
	$effect(() => {
		if ((page.state as { drawer?: unknown }).drawer) void invalidate(() => false, true);
	});
</script>

<LateAnswerHarness />
