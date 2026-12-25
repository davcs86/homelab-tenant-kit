<script lang="ts">
	import { Card, Field, Fieldset, Input, RadioGroup } from '../../src/lib/index.js';
</script>

<div class="px-4">
	<Card.Root>
		<Card.Content>
			<Fieldset legend="When">
				<Field label="Date">
					{#snippet children(control)}<Input {...control} type="date" />{/snippet}
				</Field>
			</Fieldset>
			<RadioGroup.Root name="units" legend="Distances and speeds in" value="metric">
				<RadioGroup.Item value="metric">Metric</RadioGroup.Item>
				<RadioGroup.Item value="imperial">Imperial</RadioGroup.Item>
			</RadioGroup.Root>
		</Card.Content>
	</Card.Root>
</div>
