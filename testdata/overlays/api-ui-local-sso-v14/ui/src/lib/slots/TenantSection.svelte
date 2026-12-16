<script lang="ts">
	// Kit CI's overlay: shows what the section's load returned.
	let { data }: { data: { username: string } } = $props();
</script>

<p data-testid="tenant-section">Loaded for {data.username}</p>
