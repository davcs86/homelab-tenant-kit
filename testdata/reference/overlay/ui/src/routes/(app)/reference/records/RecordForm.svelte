<script lang="ts">
	import type { SubmitFunction } from '$app/forms';
	import { enhance } from '$app/forms';
	import {
		Button,
		Field,
		FormActions,
		FormCancel,
		Input,
		RadioGroup,
		Textarea
	} from '@hom3lab/tenant-kit-ui';

	// An item's fields, for Add item and Edit item: each posts without JavaScript, and with it through `submit`.
	type Values = { name: string; kind: string; due: string; note: string };
	let {
		action,
		label,
		kinds,
		values,
		errors = {},
		submit
	}: {
		action: string;
		/** The submit button's label. */
		label: string;
		kinds: string[];
		values?: Values;
		errors?: Record<string, string>;
		submit: SubmitFunction;
	} = $props();
</script>

<form method="POST" {action} class="flex flex-col gap-3.5" novalidate use:enhance={submit}>
	<Field label="Name" error={errors.name}>
		{#snippet children(control)}
			<Input {...control} name="name" autocomplete="off" value={values?.name ?? ''} />
		{/snippet}
	</Field>
	<RadioGroup.Root legend="Kind" name="kind" value={values?.kind ?? ''} error={errors.kind}>
		{#each kinds as kind (kind)}
			<RadioGroup.Item value={kind}>{kind}</RadioGroup.Item>
		{/each}
	</RadioGroup.Root>
	<Field label="Due" error={errors.due}>
		{#snippet children(control)}
			<Input {...control} type="date" name="due" value={values?.due ?? ''} />
		{/snippet}
	</Field>
	<Field label="Note">
		{#snippet children(control)}
			<Textarea {...control} name="note" value={values?.note ?? ''} />
		{/snippet}
	</Field>
	<FormActions>
		<Button type="submit" size="lg">{label}</Button>
		<FormCancel href="/reference/records" />
	</FormActions>
</form>
