<script lang="ts">
	import { enhance } from '$app/forms';
	import {
		Button,
		Field,
		FormCancel,
		FormFrame,
		Input,
		savedAs
	} from '../../../../../../src/lib/index.js';

	// A form page as a tenant writes it: the same page is the no-JS route and, in embed mode, the sheet's body.
	let { data, form }: { data: { team: string }; form?: { message?: string } | null } = $props();
</script>

<FormFrame documentTitle="Add user">
	{#snippet chrome()}
		<a href="/users">Back to users</a>
		<h1>Add user</h1>
	{/snippet}
	<form method="POST" action="?/create" novalidate use:enhance={savedAs('User added')}>
		<p>Team {data.team}</p>
		{#if form?.message}<p>Answer: {form.message}</p>{/if}
		<Field label="Username">
			{#snippet children(control)}
				<Input {...control} name="username" />
			{/snippet}
		</Field>
		<Field label="Note">
			{#snippet children(control)}
				<Input {...control} name="note" />
			{/snippet}
		</Field>
		<div class="flex gap-2">
			<Button type="submit" size="lg" class="flex-1">Add user</Button>
			<FormCancel href="/users" />
		</div>
	</form>
</FormFrame>
