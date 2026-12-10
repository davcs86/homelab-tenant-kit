<script lang="ts">
	import { FormFrame, PageHeader } from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../../../../lib/app.js';
	import RecordForm from '../../RecordForm.svelte';
	import { savedInSheet } from '../../sheet.js';

	// Edit item: in a sheet over the list with JavaScript, this page without it.
	let { data, form } = $props();
</script>

<FormFrame documentTitle="Edit {data.item.name} · {appName}">
	{#snippet chrome()}
		<PageHeader
			title="Edit {data.item.name}"
			back={{ href: '/reference/records', label: 'Items' }}
		/>
	{/snippet}
	<RecordForm
		action="/reference/records/{data.item.id}/edit"
		label="Save"
		kinds={data.kinds}
		values={form?.item ?? data.item}
		errors={form?.errors}
		submit={savedInSheet('Item saved')}
	/>
</FormFrame>
