<script lang="ts">
	import { Checkbox, Fieldset } from '../../src/lib/index.js';

	let {
		hint,
		error,
		disabled,
		describedby
	}: { hint?: string; error?: string; disabled?: boolean; describedby?: string } = $props();
</script>

<Fieldset legend="Scopes" id="scopes" {hint} {error} {disabled} aria-describedby={describedby}>
	<Checkbox name="scopes" value="items.read">items.read</Checkbox>
	<Checkbox name="scopes" value="items.write">items.write</Checkbox>
</Fieldset>
<p id="note">A note beside the group.</p>
