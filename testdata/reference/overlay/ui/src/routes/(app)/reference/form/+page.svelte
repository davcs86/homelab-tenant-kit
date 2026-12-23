<script lang="ts">
	import { enhance } from '$app/forms';
	import {
		Alert,
		Button,
		Checkbox,
		Field,
		FormActions,
		FormCancel,
		FormErrorSummary,
		FormFrame,
		Input,
		PageHeader,
		Textarea
	} from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../../lib/app.js';

	// A wide two-column form (DESIGN §2.1): from 1280 px the primary fields on the left, the optional ones and the
	// notes on the right, and Save and Cancel under the left column though last in the DOM and in tab order. Below
	// 1280 px it is one column in the same order.
	let { form } = $props();

	const errors = $derived<Record<string, string>>(
		form && 'errors' in form ? (form.errors ?? {}) : {}
	);
	const values = $derived(form?.values);
	const summary = $derived(
		Object.entries(errors).map(([field, message]) => ({ field: `field-${field}`, message }))
	);
</script>

<FormFrame documentTitle="Event · {appName}">
	{#snippet chrome()}
		<PageHeader title="Event" back={{ href: '/reference/records', label: 'Items' }} />
	{/snippet}
	<form
		method="POST"
		novalidate
		use:enhance={() =>
			({ update }) =>
				update({ reset: false })}
		class="flex flex-col gap-3.5 xl:grid xl:grid-cols-[repeat(2,minmax(0,448px))] xl:grid-rows-[auto_1fr] xl:gap-x-6 xl:gap-y-4.5"
	>
		{#if summary.length > 0}
			<FormErrorSummary errors={summary} class="xl:col-span-2" />
		{/if}
		{#if form && 'saved' in form}
			<Alert.Root class="xl:col-span-2">
				<Alert.Description>Event saved.</Alert.Description>
			</Alert.Root>
		{/if}
		<fieldset class="contents xl:flex xl:flex-col xl:gap-3.5">
			<legend class="sr-only">What and when</legend>
			<Field id="field-title" label="Title" error={errors.title}>
				{#snippet children(control)}
					<Input {...control} name="title" autocomplete="off" value={values?.title ?? ''} />
				{/snippet}
			</Field>
			<Field id="field-starts" label="Starts" error={errors.starts}>
				{#snippet children(control)}
					<Input {...control} type="date" name="starts" value={values?.starts ?? ''} />
				{/snippet}
			</Field>
		</fieldset>
		<fieldset class="contents xl:row-span-2 xl:flex xl:flex-col xl:gap-3.5">
			<legend class="sr-only">Optional</legend>
			<Field id="field-place" label="Place (optional)">
				{#snippet children(control)}
					<Input {...control} name="place" autocomplete="off" value={values?.place ?? ''} />
				{/snippet}
			</Field>
			<Checkbox name="reminder" value="yes">Remind me the day before</Checkbox>
			<Field id="field-notes" label="Notes (optional)">
				{#snippet children(control)}
					<Textarea {...control} name="notes" rows={5} value={values?.notes ?? ''} />
				{/snippet}
			</Field>
		</fieldset>
		<FormActions class="xl:self-start">
			<Button type="submit" size="lg">Save</Button>
			<FormCancel href="/reference/records" />
		</FormActions>
	</form>
</FormFrame>
