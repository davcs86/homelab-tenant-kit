<script lang="ts">
	import { enhance } from '$app/forms';
	import { Button, Field, FormFrame, Input, savedAs } from '../../../../../../src/lib/index.js';

	// A form whose action knows a repeated request by its key, as the add-screen skill shows.
</script>

<FormFrame documentTitle="Add entry">
	{#snippet chrome()}
		<h1>Add entry</h1>
	{/snippet}
	<form method="POST" novalidate use:enhance={savedAs('Entry added')}>
		<input type="hidden" name="idempotency-key" value="from-the-page" />
		<Field label="Title">
			{#snippet children(control)}
				<Input {...control} name="title" />
			{/snippet}
		</Field>
		<Button type="submit" size="lg">Save</Button>
	</form>
</FormFrame>
