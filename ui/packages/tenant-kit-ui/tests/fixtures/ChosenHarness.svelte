<script lang="ts">
	import { enhance } from '$app/forms';
	import { page } from '$app/state';
	import { Checkbox, Field, Input, RadioGroup, once } from '../../src/lib/index.js';

	// A choice that sets the field after it, as a medication sets its own amount; the answer words all of them anew.
	let { sendsItself = false }: { sendsItself?: boolean } = $props();
	const own: Record<string, string> = { a: '0.25', b: '2.5' };
	const form = $derived(page.form as { kind?: string; amount?: string; roles?: string[] } | null);
	let kind = $derived(form?.kind ?? 'a');
	let amount = $derived(form?.amount ?? own.a);
	let roles = $derived(form?.roles ?? []);
</script>

<form
	method="POST"
	use:enhance={once(
		() =>
			async ({ update }) =>
				update({ reset: false })
	)}
	onchange={(e) => sendsItself && e.currentTarget.requestSubmit()}
>
	<RadioGroup.Root
		name="kind"
		legend="Kind"
		bind:value={kind}
		onValueChange={(k) => (amount = own[k])}
	>
		<RadioGroup.Item value="a">First</RadioGroup.Item>
		<RadioGroup.Item value="b">Second</RadioGroup.Item>
	</RadioGroup.Root>
	<Field label="Amount">
		{#snippet children(control)}
			<Input {...control} name="amount" bind:value={amount} />
		{/snippet}
	</Field>
	<Checkbox
		name="roles"
		value="admin"
		checked={roles.includes('admin')}
		onchange={(e) => (roles = e.currentTarget.checked ? ['admin'] : [])}
	>
		admin
	</Checkbox>
	<p data-testid="chosen">{kind} {amount} {roles.join()}</p>
	<button>Save</button>
</form>
