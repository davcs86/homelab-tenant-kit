<script lang="ts">
	import { Tabs } from '../../src/lib/index.js';
</script>

<Tabs.Root value="weight">
	<Tabs.List aria-label="Measures">
		<Tabs.Trigger value="weight">Weight</Tabs.Trigger>
		<Tabs.Trigger value="length">Length</Tabs.Trigger>
		<Tabs.Trigger value="head">Head</Tabs.Trigger>
	</Tabs.List>
	<Tabs.Content value="weight">Weight panel</Tabs.Content>
	<Tabs.Content value="length">Length panel</Tabs.Content>
	<Tabs.Content value="head">Head panel</Tabs.Content>
</Tabs.Root>
