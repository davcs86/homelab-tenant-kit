<script lang="ts">
	import * as Alert from '../components/alert/index.js';

	// A failed save, above its form (DESIGN §4.3).
	let { failure }: { failure: string } = $props();
</script>

<Alert.Root variant="destructive">
	<Alert.Description><strong>Couldn't save.</strong> {failure}</Alert.Description>
</Alert.Root>
