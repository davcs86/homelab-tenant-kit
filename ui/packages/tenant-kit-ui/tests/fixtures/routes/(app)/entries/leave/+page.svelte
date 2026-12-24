<script lang="ts">
	import { FormFrame, PageHeader, toast } from '../../../../../../src/lib/index.js';
	import AlertDialogHarness from '../../../../AlertDialogHarness.svelte';

	// A page that asks before what it does, which the shell opens in a sheet.
</script>

<FormFrame documentTitle="Leave">
	{#snippet chrome()}<PageHeader title="Leave" />{/snippet}
	<AlertDialogHarness onconfirm={() => toast('Answered')} />
</FormFrame>
