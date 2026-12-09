<script lang="ts">
	import { ToggleGroup } from '../../src/lib/index.js';

	let value = $state<string[]>(['read']);
</script>

<ToggleGroup.Root type="multiple" bind:value aria-label="Show">
	<ToggleGroup.Item value="read">Read</ToggleGroup.Item>
	<ToggleGroup.Item value="write">Write</ToggleGroup.Item>
	<ToggleGroup.Item value="admin">Admin</ToggleGroup.Item>
</ToggleGroup.Root>
<output>{value.join(',')}</output>
