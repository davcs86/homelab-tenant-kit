<script lang="ts">
	import { enhance } from '$app/forms';
	import { Button, Field, FormFrame, Input, savedAs } from '../../../../../../src/lib/index.js';
	import { saved } from '../../../../saved-options.js';

	// A form page whose savedAs options a test chooses (saved-options.ts).
	let { form }: { form?: { message?: string } | null } = $props();
</script>

<FormFrame documentTitle="Add item">
	{#snippet chrome()}
		<h1>Add item</h1>
	{/snippet}
	<form method="POST" action="?/create" novalidate use:enhance={savedAs(saved.options)}>
		{#if form?.message}<p>Answer: {form.message}</p>{/if}
		<Field label="Name">
			{#snippet children(control)}
				<Input {...control} name="name" />
			{/snippet}
		</Field>
		<Button type="submit" size="lg">Add item</Button>
	</form>
</FormFrame>
