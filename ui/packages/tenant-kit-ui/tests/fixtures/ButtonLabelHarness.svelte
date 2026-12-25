<script lang="ts">
	import { Button, Toggle, ToggleGroup, toggleVariants } from '../../src/lib/index.js';

	const label = 'Turn on reminders on this device';
</script>

<div class="flex flex-col gap-3">
	<div data-testid="column" class="flex flex-col items-start"><Button>{label}</Button></div>
	<form data-testid="form"><Button>{label}</Button></form>
	<div data-testid="link" class="flex flex-wrap gap-2">
		<Button href="#more" variant="outline">{label}</Button>
	</div>
	<div data-testid="row" class="flex items-center gap-2">
		<span class="min-w-0">A line of text beside the button that takes more than its share</span>
		<Button variant="outline">Send again</Button>
	</div>
	<div data-testid="toggle"><Toggle pressed>{label}</Toggle></div>
	<div data-testid="chip">
		<ToggleGroup.Root type="multiple" aria-label="Reminders">
			<ToggleGroup.Item value="device">{label}</ToggleGroup.Item>
		</ToggleGroup.Root>
	</div>
	<div data-testid="chip link">
		<a href="#on" class={toggleVariants({ pressed: true })}>{label}</a>
	</div>
</div>
