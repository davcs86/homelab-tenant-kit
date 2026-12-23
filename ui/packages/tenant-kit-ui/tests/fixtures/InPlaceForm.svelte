<script lang="ts">
	import { enhance } from '$app/forms';
	import { Button, Checkbox, Field, Input, NativeSelect, once } from '../../src/lib/index.js';
	import { late } from './late.svelte.js';

	// A form in place whose fields are filled from the page's data, bound and one way.
	let { form }: { form?: { name?: string } | null } = $props();
	let name = $derived(form?.name ?? late.stored.name);
</script>

<form
	method="POST"
	novalidate
	use:enhance={once(
		() =>
			({ update }) =>
				update({ reset: late.reset })
	)}
>
	<Field label="Name">
		{#snippet children(control)}
			<Input {...control} name="name" bind:value={name} />
		{/snippet}
	</Field>
	<p>Named {name}</p>
	<Field label="Kind">
		{#snippet children(control)}
			<NativeSelect {...control} name="kind" value={late.stored.kind}>
				<option value="a">A</option>
				<option value="b">B</option>
			</NativeSelect>
		{/snippet}
	</Field>
	<Checkbox name="daily" checked={late.stored.daily}>Daily</Checkbox>
	<Button type="submit">Save</Button>
</form>
