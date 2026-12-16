<script lang="ts">
	import { Alert, Button, Field, Input } from '@hom3lab/tenant-kit-ui';

	// Kit CI's overlay: a section with a form action of its own, and its answer as form.
	let { form }: { data: unknown; form?: { saved?: string; message?: string } | null } = $props();
</script>

<form method="POST" action="?/nickname.save" class="flex flex-col gap-3">
	<Field label="Nickname">
		{#snippet children(control)}
			<Input {...control} name="nickname" />
		{/snippet}
	</Field>
	<Button type="submit">Save nickname</Button>
</form>
{#if form?.saved}
	<Alert.Root class="mt-3"><Alert.Description>Nickname saved: {form.saved}</Alert.Description></Alert.Root>
{/if}
{#if form?.message}
	<Alert.Root variant="destructive" class="mt-3"><Alert.Description>{form.message}</Alert.Description></Alert.Root>
{/if}
