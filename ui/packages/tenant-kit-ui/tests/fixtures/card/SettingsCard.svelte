<script lang="ts">
	import { untrack } from 'svelte';
	import { enhance } from '$app/forms';
	import { Button, Toaster } from '../../../src/lib/index.js';
	import { CardForm } from './card-form.svelte.js';

	let { action = '?/wheel' }: { action?: string } = $props();

	const card = untrack(() => new CardForm('Wheel', undefined));
</script>

<form method="POST" {action} novalidate use:enhance={card.submit}>
	<label>Circumference <input name="wheel" /></label>
	{#if card.answer?.refused}<p>{card.answer.refused}</p>{/if}
	<Button type="submit" variant="outline" size="sm" aria-busy={card.busy}>Save</Button>
</form>
<Toaster />
