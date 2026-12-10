<script lang="ts">
	import type { SubmitFunction } from '$app/forms';
	import { enhance } from '$app/forms';
	import { Button, Field, FormCancel, Input, RadioGroup, Textarea } from '@hom3lab/tenant-kit-ui';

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
	<RadioGroup.Root legend="Kind" name="kind" value={values?.kind ?? ''}>
		{#each kinds as kind (kind)}
			<RadioGroup.Item value={kind}>{kind}</RadioGroup.Item>
		{/each}
	</RadioGroup.Root>
	{#if errors.kind}<p class="text-(length:--font-size-secondary-sm) text-destructive">
			{errors.kind}
		</p>{/if}
	<Field label="Due" hint="As YYYY-MM-DD" error={errors.due}>
		{#snippet children(control)}
			<Input {...control} name="due" autocomplete="off" value={values?.due ?? ''} />
		{/snippet}
	</Field>
	<Field label="Note">
		{#snippet children(control)}
			<Textarea {...control} name="note" value={values?.note ?? ''} />
		{/snippet}
	</Field>
	<div class="grid grid-cols-[repeat(auto-fit,minmax(9.375rem,1fr))] gap-2">
		<Button type="submit" size="lg">{label}</Button>
		<FormCancel href="/reference/records" />
	</div>
</form>
