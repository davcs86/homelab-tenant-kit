<script lang="ts">
	import * as Alert from '../components/alert/index.js';
	import { Button } from '../components/button/index.js';
	import { fieldsOf, type PostData } from './post-action.js';

	// Without JavaScript, the page a save redirected to says what was saved and offers Undo (PATTERNS P2): a form that
	// posts the undo action with data, as the toast's Undo (savedAs's undo) does with JavaScript.
	let {
		message,
		action,
		data = {},
		label = 'Undo'
	}: { message: string; action: string; data?: PostData; label?: string } = $props();
</script>

<Alert.Root class="flex items-center gap-3">
	<Alert.Description class="flex-1">{message}</Alert.Description>
	<form method="POST" {action} class="contents">
		{#each fieldsOf(data) as [name, value], i (i)}
			<input type="hidden" {name} {value} />
		{/each}
		<Button type="submit" variant="outline" size="sm">{label}</Button>
	</form>
</Alert.Root>
