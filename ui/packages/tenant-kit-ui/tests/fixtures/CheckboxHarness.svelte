<script lang="ts">
	import { Checkbox, Label } from '../../src/lib/index.js';

	let checked = $state(false);
	let indeterminate = $state(true);
</script>

<form aria-label="Notify">
	<Checkbox name="notify" value="email" bind:checked>Email me</Checkbox>
	<Checkbox name="notify" value="sms" bind:indeterminate>Text me</Checkbox>
	<Checkbox id="bare" name="notify" value="post" />
	<Label for="bare">Post</Label>
</form>
<output>{checked ? 'on' : 'off'}</output>
