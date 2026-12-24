<script lang="ts">
	import { Checkbox, Label, Switch } from '../../src/lib/index.js';
</script>

<Checkbox name="row" disabled>In a row</Checkbox>
<div class="flex items-center gap-3">
	<Checkbox id="box" name="box" disabled />
	<Label for="box">Beside its label</Label>
</div>
<div class="flex items-center gap-3">
	<Switch id="switch" disabled />
	<Label for="switch">Reports</Label>
</div>
<fieldset disabled>
	<legend>Group</legend>
	<Checkbox name="group">In a disabled group</Checkbox>
</fieldset>
<Checkbox name="on">Not disabled</Checkbox>
