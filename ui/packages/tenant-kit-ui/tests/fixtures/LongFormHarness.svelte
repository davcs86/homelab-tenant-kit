<script lang="ts">
	import { enhance } from '$app/forms';
	import { page } from '$app/state';
	import {
		Button,
		Field,
		FormActions,
		FormErrorSummary,
		FormFrame,
		FormSheet,
		Input,
		PageHeader,
		savedAs
	} from '../../src/lib/index.js';

	// The form as a kit page draws it: `answer` is its form action's refusal, errors what it says of the fields.
	type Answer = { message?: string; errors?: { field?: string; message: string }[] };
	let { sheet, answer }: { sheet: boolean; answer?: Answer } = $props();
	const form = $derived((page.form as Answer | null) ?? answer);
	const errors = $derived(form?.errors ?? []);
</script>

{#snippet entry()}
	<FormFrame documentTitle="Add entry" answer={form}>
		{#snippet chrome()}<PageHeader title="Add entry" />{/snippet}
		<form method="POST" use:enhance={savedAs('Entry added')} class="flex flex-col gap-3.5">
			<FormErrorSummary {errors} />
			{#each { length: 14 }, i}
				<Field label="Field {i + 1}" id="field-{i + 1}">
					{#snippet children(control)}<Input {...control} name="field-{i + 1}" />{/snippet}
				</Field>
			{/each}
			<FormActions><Button type="submit">Save</Button></FormActions>
		</form>
	</FormFrame>
{/snippet}

{#if sheet}
	<FormSheet title="Add entry" open onClose={() => {}}>{@render entry()}</FormSheet>
{:else}
	{@render entry()}
{/if}
