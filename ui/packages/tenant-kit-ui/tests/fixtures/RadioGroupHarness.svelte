<script lang="ts">
	import { RadioGroup } from '../../src/lib/index.js';

	let {
		onValueChange,
		hint,
		error
	}: { onValueChange?: (value: string) => void; hint?: string; error?: string } = $props();
	let value = $state('light');
</script>

<RadioGroup.Root legend="Theme" name="theme" bind:value {onValueChange} {hint} {error}>
	<RadioGroup.Item value="light" description="Bright background.">Light</RadioGroup.Item>
	<RadioGroup.Item value="dark" description="Dimmed background.">Dark</RadioGroup.Item>
	<RadioGroup.Item value="auto">Auto</RadioGroup.Item>
</RadioGroup.Root>
<output>{value}</output>
