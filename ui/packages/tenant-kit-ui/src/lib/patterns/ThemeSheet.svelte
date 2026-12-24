<script lang="ts">
	import { Button } from '../components/button/index.js';
	import * as RadioGroup from '../components/radio-group/index.js';
	import * as Sheet from '../components/sheet/index.js';
	import { getTheme, parseTheme, setTheme, type Theme } from '../theme.js';

	// Change theme (P8): the choice applies at once and is stored; Auto follows the device live.
	let { open = $bindable(false) }: { open?: boolean } = $props();

	// In THEMES order: value, label, one-line description.
	const OPTIONS: [Theme, string, string][] = [
		['light', 'Light', 'Bright background.'],
		['dark', 'Dark', 'Dimmed background, easier at night.'],
		['auto', 'Auto', 'Follows your device setting.']
	];

	let value = $state<Theme>('auto');

	// Opens on the stored choice.
	$effect.pre(() => {
		if (open) value = getTheme();
	});
</script>

<Sheet.Root bind:open>
	<Sheet.Content>
		<Sheet.Header>
			<Sheet.Title>Change theme</Sheet.Title>
			<Sheet.Description class="sr-only">Choose how the app looks.</Sheet.Description>
		</Sheet.Header>
		<RadioGroup.Root
			legend="Theme"
			name="theme"
			class="[&>legend]:sr-only"
			bind:value
			onValueChange={(next) => setTheme(parseTheme(next))}
		>
			{#each OPTIONS as [theme, label, description] (theme)}
				<RadioGroup.Item value={theme} {description}>{label}</RadioGroup.Item>
			{/each}
		</RadioGroup.Root>
		<Sheet.Footer>
			<Button size="lg" onclick={() => (open = false)}>Done</Button>
		</Sheet.Footer>
	</Sheet.Content>
</Sheet.Root>
