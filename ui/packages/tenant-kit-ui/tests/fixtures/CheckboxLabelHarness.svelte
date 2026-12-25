<script lang="ts">
	import { Card, Checkbox } from '../../src/lib/index.js';

	const label = 'Send the summary automatically';
</script>

<div class="px-4">
	<Card.Root>
		<Card.Content>
			<div data-testid="label"><Checkbox>{label}</Checkbox></div>
			<div data-testid="description">
				<Checkbox description="Once each week">{label}</Checkbox>
			</div>
			<div data-testid="too long"><Checkbox>Benachrichtigungseinstellungen</Checkbox></div>
		</Card.Content>
	</Card.Root>
</div>
