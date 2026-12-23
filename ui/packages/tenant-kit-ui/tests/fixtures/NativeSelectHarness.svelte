<script lang="ts">
	import { Field, NativeSelect } from '../../src/lib/index.js';

	let { error, disabled = false }: { error?: string; disabled?: boolean } = $props();
	let value = $state('30');
</script>

<form aria-label="Token">
	<Field label="Expires after" hint="Then it stops working" {error}>
		{#snippet children(control)}
			<NativeSelect {...control} name="days" {disabled} bind:value>
				<option value="7">7 days</option>
				<option value="30">30 days</option>
			</NativeSelect>
		{/snippet}
	</Field>
	<!-- Without a bound value, the option marked selected is chosen, as on a page rendered by the server. -->
	<Field label="Unit">
		{#snippet children(control)}
			<NativeSelect {...control} name="unit">
				<option value="kg">Kilograms</option>
				<option value="lb" selected>Pounds</option>
			</NativeSelect>
		{/snippet}
	</Field>
</form>
<output>{value}</output>
