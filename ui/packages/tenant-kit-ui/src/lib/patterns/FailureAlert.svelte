<script lang="ts">
	import * as Alert from '../components/alert/index.js';
	import { Button } from '../components/button/index.js';
	import type { Told } from './places.js';

	// A failed save, above its form or with its action (DESIGN §4.3, §8.2); a sentence of the page stands alone.
	let { failure }: { failure: Told | string } = $props();
	const told = $derived<Partial<Told>>(
		typeof failure === 'string' ? { sentence: failure } : failure
	);
</script>

<Alert.Root variant="destructive">
	<Alert.Description>
		{#if told.title}<strong>{told.title}</strong>{/if}
		{told.sentence}
	</Alert.Description>
	{#if told.offer === 'sign-in'}
		<!-- A new tab, so what was typed stays here. -->
		<Button variant="outline" href="/login" target="_blank">Sign in</Button>
	{:else if told.offer === 'reload'}
		<Button variant="outline" onclick={() => location.reload()}>Reload</Button>
	{/if}
</Alert.Root>
