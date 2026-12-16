<script lang="ts">
	import { Alert, Button } from '@hom3lab/tenant-kit-ui';

	// Kit CI's overlay: shown only to a person holding a role.
	let { data, form }: { data: { username: string }; form?: { pinged?: boolean } | null } = $props();
</script>

<p data-testid="with-role">Shown to {data.username}, who holds a role</p>
<form method="POST" action="?/with-role.ping" class="mt-3">
	<Button type="submit" variant="outline">Ping</Button>
</form>
{#if form?.pinged}
	<Alert.Root class="mt-3"><Alert.Description>Pinged</Alert.Description></Alert.Root>
{/if}
