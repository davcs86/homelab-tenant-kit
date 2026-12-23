<script lang="ts">
	import * as Alert from '../components/alert/index.js';
	import { Button } from '../components/button/index.js';
	import type { SaveFailure } from './save-failure.js';

	// A failed save, above its form or with its action (DESIGN §4.3, §8.2).
	let { failure }: { failure: Omit<SaveFailure, 'outcome'> } = $props();
</script>

<Alert.Root variant="destructive">
	<Alert.Description><strong>{failure.title}</strong> {failure.sentence}</Alert.Description>
	{#if failure.offer === 'sign-in'}
		<!-- A new tab, so what was typed stays here. -->
		<Button variant="outline" href="/login" target="_blank">Sign in</Button>
	{:else if failure.offer === 'reload'}
		<Button variant="outline" onclick={() => location.reload()}>Reload</Button>
	{/if}
</Alert.Root>
