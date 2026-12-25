<script lang="ts">
	import { Card, RadioGroup } from '../../src/lib/index.js';

	const label = 'Send the summary automatically';
</script>

<div class="px-4">
	<Card.Root>
		<Card.Content>
			<RadioGroup.Root legend="Summary" name="summary" value="label">
				<RadioGroup.Item value="label">{label}</RadioGroup.Item>
				<RadioGroup.Item value="description" description="Once each week">{label}</RadioGroup.Item>
				<RadioGroup.Item value="short">Never</RadioGroup.Item>
			</RadioGroup.Root>
		</Card.Content>
	</Card.Root>
</div>
