<script lang="ts">
	import { enhance } from '$app/forms';
	import { Button, FormFrame, savedAs } from '../../../../../../../src/lib/index.js';
</script>

<FormFrame documentTitle="Edit item">
	{#snippet chrome()}
		<h1>Edit item</h1>
	{/snippet}
	<form method="POST" novalidate use:enhance={savedAs('Item saved')}>
		<Button type="submit" size="lg">Edit item</Button>
	</form>
</FormFrame>
