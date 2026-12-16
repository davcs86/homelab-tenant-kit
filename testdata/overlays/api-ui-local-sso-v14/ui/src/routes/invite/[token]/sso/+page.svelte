<script lang="ts">
	// Kit CI's overlay: what the tenant purpose proved, or why it refused.
	let { data } = $props();
</script>

{#if data.proven}
	<p data-testid="proven">Proven: {data.proven.username} in {data.proven.groups.join(', ')}</p>
{:else}
	<p data-testid="proven">Nothing proven</p>
{/if}
{#if data.reason}
	<p data-testid="reason">Refused: {data.reason}</p>
{/if}
<form method="POST" action={data.start}>
	<button type="submit">Prove who you are with SSO</button>
</form>
