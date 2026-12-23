<script lang="ts">
	import { enhance } from '$app/forms';
	import {
		Button,
		Field,
		FormActions,
		FormFrame,
		FormSheet,
		Input,
		PageHeader,
		savedAs
	} from '../../src/lib/index.js';

	let { sheet }: { sheet: boolean } = $props();
</script>

{#snippet form()}
	<FormFrame documentTitle="Add entry">
		{#snippet chrome()}<PageHeader title="Add entry" />{/snippet}
		<form method="POST" use:enhance={savedAs('Entry added')} class="flex flex-col gap-3.5">
			{#each { length: 14 }, i}
				<Field label="Field {i + 1}">
					{#snippet children(control)}<Input {...control} name="field-{i + 1}" />{/snippet}
				</Field>
			{/each}
			<FormActions><Button type="submit">Save</Button></FormActions>
		</form>
	</FormFrame>
{/snippet}

{#if sheet}
	<FormSheet title="Add entry" open onClose={() => {}}>{@render form()}</FormSheet>
{:else}
	{@render form()}
{/if}
