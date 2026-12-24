<script lang="ts">
	import { FormFrame, PageHeader, savedAs } from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../../../lib/app.js';
	import RecordForm from '../RecordForm.svelte';

	// Add item: in a sheet over the list with JavaScript, this page without it.
	let { data, form } = $props();
</script>

<FormFrame documentTitle="Add item · {appName}">
	{#snippet chrome()}
		<PageHeader title="Add item" back={{ href: '/reference/records', label: 'Items' }} />
	{/snippet}
	<RecordForm
		action="/reference/records/new"
		label="Add item"
		kinds={data.kinds}
		values={form?.item}
		errors={form?.errors}
		submit={savedAs('Item added')}
	/>
</FormFrame>
